package collect

import (
	"context"
	"encoding/binary"
	"errors"
	"sort"
	"sync"
	"time"

	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/half-life/core/internal/quota"
)

// Chain read settings. Every launch is read once from Solana, within three
// hours of its birth: its mint account, its pool account (which names the
// creator), its largest token accounts and who owns them.
const (
	chainLoop      = "chain"
	chainRPCPerDay = 120000
	ChainPerRun    = 400 // launches a run; a run is every 2 minutes
	chainBatch     = 50
	chainWindow    = 3 * time.Hour
	chainFails     = 5 // unanswered reads after which a run ends early
	Top10Limit     = 0.30
	DevHeldLimit   = 0.10
)

const (
	systemProgram = "11111111111111111111111111111111"
	tokenProgram  = "TokenkegQfeZyiNwAJbNbGKPFXCWuBvf9Ss623VQ5DA"
	token2022     = "TokenzQdBNbLqP5VEhdkAS6EPFLC1PHnBqCXEpPxuEb"
)

// creatorAt is where a launch pool's account names the wallet that made the
// token, by the program that owns the pool. Each was read from real pools
// on 6 Dec 2026 and matched the wallet that paid for the token's first
// transaction (pump.fun 3 of 3, Meteora DBC 3 of 3, LaunchLab 14 of 14).
// A pool of any other program names no creator here.
var creatorAt = map[string]int{
	"6EF8rrecthR5Dkzon8Nwu78hRvfCKubJ14M5uBEwF6P": 49,  // pump.fun BondingCurve.creator
	"dbcij3LWUppWqq96dh6gJWwBifmcGfLSB5D4DuSMaqN": 104, // Meteora DBC VirtualPool.creator
	"LanMV9sAd7wArD4vJFi2qDdfnVhFxYSUg6eADduJ3uj": 333, // Raydium LaunchLab PoolState.creator
}

// riskyExtensions are the Token-2022 extensions that let someone other
// than the holder move, freeze or tax tokens, by their type number.
var riskyExtensions = map[uint16]bool{
	1: true, 6: true, 9: true, 12: true, 14: true, // transfer fee, default state, non-transferable, permanent delegate, transfer hook
}

// CheckRow is one check result as stored.
type CheckRow struct {
	ID, Outcome, Reason, Claim, Source string
	Value, Threshold                   *float64
	Hash                               *string
}

func pass(ok bool) string {
	if ok {
		return "pass"
	}
	return "fail"
}

func f(v float64) *float64 { return &v }

// Mint is what a mint account says.
type Mint struct {
	Program       string
	MintAuthority bool
	Freeze        bool
	Supply        uint64
	Risky         int
}

// parseMint reads a mint account of either token program; nil when the
// account is not a mint.
func parseMint(a *account) *Mint {
	if a == nil || len(a.Data) < 82 || (a.Owner != tokenProgram && a.Owner != token2022) {
		return nil
	}
	b := a.Data
	m := &Mint{Program: a.Owner, MintAuthority: binary.LittleEndian.Uint32(b[0:4]) == 1, Supply: binary.LittleEndian.Uint64(b[36:44]),
		Freeze: binary.LittleEndian.Uint32(b[46:50]) == 1}
	// Token-2022: after the 165-byte base and the account type come the
	// extensions, each a type, a length and that many bytes
	if a.Owner == token2022 && len(b) > 166 && b[165] == 1 {
		for i := 166; i+4 <= len(b); {
			typ, n := binary.LittleEndian.Uint16(b[i:]), int(binary.LittleEndian.Uint16(b[i+2:]))
			if typ == 0 {
				break
			}
			if riskyExtensions[typ] {
				m.Risky++
			}
			i += 4 + n
		}
	}
	return m
}

// Held is one token account: the wallet or program that owns it and how
// much it holds.
type Held struct {
	Owner  string
	Amount uint64
}

// HolderShares gives the share of supply the ten largest wallets hold and
// the share the creator holds. Accounts owned by a program (the launchpad's
// own pool, a locker) are not wallets and are left out of the ten.
func HolderShares(held []Held, isWallet func(owner string) bool, creator string, supply uint64) (top10, dev float64) {
	if supply == 0 {
		return 0, 0
	}
	by := map[string]uint64{}
	for _, h := range held {
		if h.Owner == creator && creator != "" {
			dev += float64(h.Amount)
		}
		if isWallet(h.Owner) {
			by[h.Owner] += h.Amount
		}
	}
	var amounts []uint64
	for _, v := range by {
		amounts = append(amounts, v)
	}
	sort.Slice(amounts, func(i, j int) bool { return amounts[i] > amounts[j] })
	for i, v := range amounts {
		if i == 10 {
			break
		}
		top10 += float64(v)
	}
	return top10 / float64(supply), dev / float64(supply)
}

const (
	claimMint    = "The creator cannot mint more of the token"
	claimFreeze  = "The creator cannot freeze holders' tokens"
	claimExt     = "The token uses no risky Token-2022 extensions"
	claimTop10   = "The ten largest wallets hold 30% or less"
	claimCreator = "The creator holds 10% or less"
)

// Checks turns what was read from Solana into the five results. A check
// whose input did not arrive is "could_not_run", never a pass.
func Checks(m *Mint, holders bool, top10 float64, creatorKnown bool, dev float64) []CheckRow {
	cnr := func(id, claim, why string) CheckRow {
		return CheckRow{ID: id, Outcome: "could_not_run", Reason: why, Claim: claim, Source: "rpc"}
	}
	if m == nil {
		const why = "the token's account could not be read"
		return []CheckRow{cnr("mint_authority", claimMint, why), cnr("freeze_authority", claimFreeze, why), cnr("token_extensions", claimExt, why),
			cnr("top10_concentration", claimTop10, why), cnr("dev_held_share", claimCreator, why)}
	}
	out := []CheckRow{
		{ID: "mint_authority", Outcome: pass(!m.MintAuthority), Claim: claimMint, Source: "rpc"},
		{ID: "freeze_authority", Outcome: pass(!m.Freeze), Claim: claimFreeze, Source: "rpc"},
		{ID: "token_extensions", Outcome: pass(m.Risky == 0), Claim: claimExt, Source: "rpc", Value: f(float64(m.Risky)), Threshold: f(0)},
	}
	switch {
	case !holders || m.Supply == 0:
		out = append(out, cnr("top10_concentration", claimTop10, "the token's holders could not be read"),
			cnr("dev_held_share", claimCreator, "the token's holders could not be read"))
	default:
		out = append(out, CheckRow{ID: "top10_concentration", Outcome: pass(top10 <= Top10Limit), Claim: claimTop10, Source: "rpc", Value: f(top10), Threshold: f(Top10Limit)})
		if creatorKnown {
			out = append(out, CheckRow{ID: "dev_held_share", Outcome: pass(dev <= DevHeldLimit), Claim: claimCreator, Source: "rpc", Value: f(dev), Threshold: f(DevHeldLimit)})
		} else {
			out = append(out, cnr("dev_held_share", claimCreator, "this launchpad's pools do not name the creator"))
		}
	}
	return out
}

// programOwned remembers accounts seen to belong to a program (pool
// authorities and curves hold many tokens' supply), so they are asked for
// once.
var programOwned sync.Map

type chainTodo struct {
	id         int64
	mint, pool string
	creator    string
	m          *Mint
	held       []Held
	holders    bool
	accounts   []string // token accounts to read: the largest, then the creator's own
}

// ChainReads reads every launch not yet read from Solana, newest first:
// the mint account, the creator its pool names, and the largest holders.
// A launch whose reads were not answered is left for the next run.
func (d *Deps) ChainReads(ctx context.Context) error {
	if d.Chain == nil {
		return nil
	}
	rpc := d.Chain()
	if rpc == nil {
		return nil
	}
	if d.Paused(ctx) {
		return ErrPaused
	}
	now := d.now()
	rows, err := d.DB.Query(ctx, `select id, base_mint, first_pool from launches
		where chain_read_at is null and born_at > $1 order by born_at desc limit $2`, now.Add(-chainWindow), ChainPerRun)
	if err != nil {
		return err
	}
	var list []*chainTodo
	for rows.Next() {
		t := &chainTodo{}
		if err := rows.Scan(&t.id, &t.mint, &t.pool); err != nil {
			rows.Close()
			return err
		}
		list = append(list, t)
	}
	rows.Close()
	fails := 0
	for i := 0; i < len(list) && fails < chainFails; i += chainBatch {
		batch := list[i:min(i+chainBatch, len(list))]
		n, err := d.chainBatch(ctx, rpc, batch)
		if err != nil {
			return err
		}
		fails += n
	}
	if fails >= chainFails {
		return errors.New("chain: Solana did not answer; the launches left are read on the next run")
	}
	return nil
}

// accountsOf reads accounts 100 a call, counting each call.
func (d *Deps) accountsOf(ctx context.Context, rpc *wallet.Client, addrs []string) ([]*account, error) {
	out := make([]*account, 0, len(addrs))
	for i := 0; i < len(addrs); i += 100 {
		if err := quota.Must(ctx, d.DB, "rpc-"+chainLoop, chainRPCPerDay); err != nil {
			return nil, err
		}
		accs, err := multipleAccounts(ctx, rpc, addrs[i:min(i+100, len(addrs))])
		if err != nil {
			return nil, err
		}
		out = append(out, accs...)
	}
	return out, nil
}

// chainBatch reads one batch and stores it; it returns how many reads
// Solana did not answer.
func (d *Deps) chainBatch(ctx context.Context, rpc *wallet.Client, batch []*chainTodo) (int, error) {
	addrs := make([]string, 0, 2*len(batch))
	for _, t := range batch {
		addrs = append(addrs, t.mint, t.pool)
	}
	accs, err := d.accountsOf(ctx, rpc, addrs)
	if err != nil {
		if stopping(err) {
			return 0, err
		}
		return chainFails, nil
	}
	fails := 0
	var tokenAccs []string
	for i, t := range batch {
		t.m = parseMint(accs[2*i])
		if p := accs[2*i+1]; p != nil {
			if at, ok := creatorAt[p.Owner]; ok && len(p.Data) >= at+32 {
				t.creator = wallet.Base58Encode(p.Data[at : at+32])
			}
		}
		if t.m == nil {
			continue
		}
		if err := quota.Must(ctx, d.DB, "rpc-"+chainLoop, chainRPCPerDay); err != nil {
			return fails, err
		}
		var res struct {
			Value []struct {
				Address string `json:"address"`
			} `json:"value"`
		}
		if err := rpc.Call(ctx, "getTokenLargestAccounts", []any{t.mint}, &res); err != nil {
			if ctx.Err() != nil {
				return fails, ctx.Err()
			}
			var re *wallet.RPCError
			if !errors.As(err, &re) {
				// no answer at all: leave the launch for the next run
				fails++
				t.m = nil
				t.pool = ""
				continue
			}
			// Solana answered that it cannot list this token's holders
		} else {
			t.holders = true
			for _, v := range res.Value {
				t.accounts = append(t.accounts, v.Address)
			}
			if t.creator != "" {
				if c, e1 := wallet.ParsePublicKey(t.creator); e1 == nil {
					if mk, e2 := wallet.ParsePublicKey(t.mint); e2 == nil {
						if ata, e3 := wallet.AssociatedTokenAddress(c, mk, wallet.MustKey(t.m.Program)); e3 == nil {
							own := ata.String()
							seen := false
							for _, a := range t.accounts {
								seen = seen || a == own
							}
							if !seen {
								t.accounts = append(t.accounts, own)
							}
						}
					}
				}
			}
		}
		tokenAccs = append(tokenAccs, t.accounts...)
	}
	held := map[string]Held{}
	if len(tokenAccs) > 0 {
		tas, err := d.accountsOf(ctx, rpc, tokenAccs)
		if err != nil {
			if stopping(err) {
				return fails, err
			}
			return chainFails, nil
		}
		var owners []string
		asked := map[string]bool{}
		for i, a := range tas {
			if a == nil || len(a.Data) < 72 {
				continue
			}
			h := Held{Owner: wallet.Base58Encode(a.Data[32:64]), Amount: binary.LittleEndian.Uint64(a.Data[64:72])}
			held[tokenAccs[i]] = h
			if _, known := programOwned.Load(h.Owner); !known && !asked[h.Owner] {
				asked[h.Owner] = true
				owners = append(owners, h.Owner)
			}
		}
		oas, err := d.accountsOf(ctx, rpc, owners)
		if err != nil {
			if stopping(err) {
				return fails, err
			}
			return chainFails, nil
		}
		for i, a := range oas {
			// an account with no data of its own, or the system program's, is a wallet
			if a != nil && a.Owner != systemProgram {
				programOwned.Store(owners[i], true)
			}
		}
	}
	isWallet := func(o string) bool {
		_, prog := programOwned.Load(o)
		return !prog
	}
	at := d.now()
	for _, t := range batch {
		if t.pool == "" {
			continue // not answered: read again on the next run
		}
		var top10, dev float64
		if t.m != nil && t.holders {
			var hs []Held
			for _, a := range t.accounts {
				if h, ok := held[a]; ok {
					hs = append(hs, h)
				}
			}
			top10, dev = HolderShares(hs, isWallet, t.creator, t.m.Supply)
		}
		var creator *string
		if t.creator != "" {
			creator = &t.creator
		}
		if _, err := d.DB.Exec(ctx, `update launches set chain_read_at = $2, creator = $3 where id = $1`, t.id, at, creator); err != nil {
			return fails, err
		}
		for _, cr := range Checks(t.m, t.holders, top10, t.creator != "", dev) {
			if _, err := d.DB.Exec(ctx, `insert into birth_checks (launch_id, check_id, outcome, reason, value, threshold, claim, source, read_at, resp_hash)
				values ($1, $2, $3, nullif($4, ''), $5, $6, $7, $8, $9, $10) on conflict do nothing`,
				t.id, cr.ID, cr.Outcome, cr.Reason, cr.Value, cr.Threshold, cr.Claim, cr.Source, at, cr.Hash); err != nil {
				return fails, err
			}
		}
	}
	return fails, nil
}

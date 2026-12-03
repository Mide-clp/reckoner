package collect

import (
	"context"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"

	"github.com/mide-clp/half-life/core/internal/cg"
)

// Birth check settings (F17).
const (
	birthLoop    = "birth"
	CheckSubPct  = 35 // the share of launches whose safety checks are read
	BirthPerRun  = 120
	Top10Limit   = 0.30
	DevHeldLimit = 0.10
)

// riskyExtensions are the Token-2022 extensions that let someone other
// than the holder move, freeze or tax tokens. Carried from
// crypto-research-harness core/internal/safety/safety.go L270.
var riskyExtensions = map[string]bool{
	"permanentDelegate": true, "transferHook": true, "transferFeeConfig": true,
	"defaultAccountState": true, "nonTransferable": true,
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

// Checks turns what was read into the five results. A check whose input
// did not arrive is "could_not_run", never a pass.
func Checks(info *cg.TokenInfo, infoHash *string, mint *clients.MintInfo, mintErr error, rpcHash *string) []CheckRow {
	var out []CheckRow
	cnr := func(id, claim, src, why string, h *string) CheckRow {
		return CheckRow{ID: id, Outcome: "could_not_run", Reason: why, Claim: claim, Source: src, Hash: h}
	}
	// authorities and extensions from the mint account (public RPC)
	if mint != nil {
		out = append(out,
			CheckRow{ID: "mint_authority", Outcome: pass(mint.MintAuthority == nil), Claim: "The creator cannot mint more of the token", Source: "rpc", Hash: rpcHash},
			CheckRow{ID: "freeze_authority", Outcome: pass(mint.FreezeAuthority == nil), Claim: "The creator cannot freeze holders' tokens", Source: "rpc", Hash: rpcHash})
		risky := 0
		for _, e := range mint.Extensions {
			if riskyExtensions[e] {
				risky++
			}
		}
		out = append(out, CheckRow{ID: "token_extensions", Outcome: pass(risky == 0), Claim: "The token uses no risky Token-2022 extensions",
			Source: "rpc", Value: f(float64(risky)), Threshold: f(0), Hash: rpcHash})
	} else if info != nil && info.AuthorityKnown {
		out = append(out,
			CheckRow{ID: "mint_authority", Outcome: pass(info.MintAuthority == nil), Claim: "The creator cannot mint more of the token", Source: "coingecko", Hash: infoHash},
			CheckRow{ID: "freeze_authority", Outcome: pass(info.FreezeAuthority == nil), Claim: "The creator cannot freeze holders' tokens", Source: "coingecko", Hash: infoHash},
			cnr("token_extensions", "The token uses no risky Token-2022 extensions", "rpc", "the mint account could not be read", nil))
	} else {
		why := "the mint account could not be read"
		if mintErr == nil {
			why = "no RPC is configured"
		}
		out = append(out,
			cnr("mint_authority", "The creator cannot mint more of the token", "rpc", why, nil),
			cnr("freeze_authority", "The creator cannot freeze holders' tokens", "rpc", why, nil),
			cnr("token_extensions", "The token uses no risky Token-2022 extensions", "rpc", why, nil))
	}
	// holder shares from CoinGecko's token info (percent there, a fraction here)
	if info != nil && info.Top10Pct != nil {
		v := *info.Top10Pct / 100
		out = append(out, CheckRow{ID: "top10_concentration", Outcome: pass(v <= Top10Limit), Claim: "The ten largest holders hold 30% or less",
			Source: "coingecko", Value: f(v), Threshold: f(Top10Limit), Hash: infoHash})
	} else {
		out = append(out, cnr("top10_concentration", "The ten largest holders hold 30% or less", "coingecko", "CoinGecko gave no holder distribution", infoHash))
	}
	if info != nil && info.DevPct != nil {
		v := *info.DevPct / 100
		out = append(out, CheckRow{ID: "dev_held_share", Outcome: pass(v <= DevHeldLimit), Claim: "The creator holds 10% or less",
			Source: "coingecko", Value: f(v), Threshold: f(DevHeldLimit), Hash: infoHash})
	} else {
		out = append(out, cnr("dev_held_share", "The creator holds 10% or less", "coingecko", "CoinGecko gave no creator holding", infoHash))
	}
	return out
}

// Births reads, for the fixed subsample, token info (name, listing,
// categories, sectors) and the five safety checks. Only launches under two hours old are read: a check is a
// birth check.
func (d *Deps) Births(ctx context.Context) error {
	now := d.now()
	var rpc *clients.Solana
	if d.RPC != nil {
		rpc = d.RPC()
	}
	rows, err := d.DB.Query(ctx, `select id, base_mint from launches
		where info_read_at is null and born_at > $1 order by born_at desc limit $2`, now.Add(-2*time.Hour), BirthPerRun)
	if err != nil {
		return err
	}
	type todo struct {
		id   int64
		mint string
	}
	var list []todo
	for rows.Next() {
		var t todo
		if err := rows.Scan(&t.id, &t.mint); err != nil {
			rows.Close()
			return err
		}
		list = append(list, t)
	}
	rows.Close()
	c := d.CG.For(birthLoop)
	for _, t := range list {
		// token info is read for the checks' fixed subsample only: every
		// launch would be about 6,700 calls a day, past the loop's ceiling,
		// which would then leave the day's later launches unread. A launch
		// outside it is marked read so it is not picked again (as Buys does).
		if !InSubsample(t.mint, CheckSubPct) {
			if _, err := d.DB.Exec(ctx, `update launches set info_read_at = $2 where id = $1`, t.id, now); err != nil {
				return err
			}
			continue
		}
		info, r, err := c.TokenInfo(ctx, t.mint)
		if err != nil && stopping(err) {
			return err
		}
		at := d.now()
		infoHash := hashOf(r)
		if info != nil {
			if err := saveInfo(ctx, d, t.id, info, at, "info_read_at"); err != nil {
				return err
			}
			if err := saveSectors(ctx, d.DB, t.id, info.Categories, at); err != nil {
				return err
			}
		} else if _, err := d.DB.Exec(ctx, `update launches set info_read_at = $2 where id = $1`, t.id, at); err != nil {
			return err
		}
		var mint *clients.MintInfo
		var mintErr error
		var rpcHash *string
		if rpc != nil {
			var rr *clients.Resp
			mint, rr, mintErr = rpc.Mint(ctx, t.mint)
			rpcHash = hashOf(rr)
		}
		for _, cr := range Checks(info, infoHash, mint, mintErr, rpcHash) {
			if _, err := d.DB.Exec(ctx, `insert into birth_checks (launch_id, check_id, outcome, reason, value, threshold, claim, source, read_at, resp_hash)
				values ($1, $2, $3, nullif($4, ''), $5, $6, $7, $8, $9, $10) on conflict do nothing`,
				t.id, cr.ID, cr.Outcome, cr.Reason, cr.Value, cr.Threshold, cr.Claim, cr.Source, at, cr.Hash); err != nil {
				return err
			}
		}
	}
	return nil
}

// saveInfo stores what token info says (listing, name, symbol) and when it
// was read, in column readCol. A listing keeps the time it was first seen.
func saveInfo(ctx context.Context, d *Deps, id int64, info *cg.TokenInfo, at time.Time, readCol string) error {
	var coin *string
	if info.CoinGeckoID != "" {
		coin = &info.CoinGeckoID
	}
	_, err := d.DB.Exec(ctx, `update launches set `+readCol+` = $2, coingecko_coin_id = coalesce(coingecko_coin_id, $3),
		listed_at = case when $3::text is not null then coalesce(listed_at, $2) else listed_at end,
		name = case when $4 = '' then name else $4 end, symbol = case when $5 = '' then symbol else $5 end where id = $1`,
		id, at, coin, info.Name, info.Symbol)
	return err
}

// Revisit settings (review finding 7): CoinGecko lists a token days after
// its launch, if ever, and its categories come later still, so token info
// read at birth is mostly empty. Launches still alive at their 7-day
// reading (a few percent of the sample) are read once more.
const (
	RevisitPerRun = 40
	revisitFloor  = 1000 // the lowest table floor
)

// Revisits reads token info again for launches alive at their 7-day
// reading (above the lowest floor, or still trading) and stores the
// listing and sectors with the time they were read.
func (d *Deps) Revisits(ctx context.Context) error {
	now := d.now()
	rows, err := d.DB.Query(ctx, `select l.id, l.base_mint from launches l join observations o on o.launch_id = l.id and o.age = '7d'
		where l.revisit_read_at is null and l.born_at > $1 and o.status = 'ok'
			and (o.reserve_usd >= $2 or o.swaps_24h > 0)
		order by l.born_at limit $3`, now.AddDate(0, 0, -30), revisitFloor, RevisitPerRun)
	if err != nil {
		return err
	}
	type todo struct {
		id   int64
		mint string
	}
	var list []todo
	for rows.Next() {
		var t todo
		if err := rows.Scan(&t.id, &t.mint); err != nil {
			rows.Close()
			return err
		}
		list = append(list, t)
	}
	rows.Close()
	c := d.CG.For(birthLoop)
	for _, t := range list {
		info, _, err := c.TokenInfo(ctx, t.mint)
		if err != nil && stopping(err) {
			return err
		}
		at := d.now()
		if info == nil {
			if _, err := d.DB.Exec(ctx, `update launches set revisit_read_at = $2 where id = $1`, t.id, at); err != nil {
				return err
			}
			continue
		}
		if err := saveInfo(ctx, d, t.id, info, at, "revisit_read_at"); err != nil {
			return err
		}
		if err := saveSectors(ctx, d.DB, t.id, info.Categories, at); err != nil {
			return err
		}
	}
	return nil
}

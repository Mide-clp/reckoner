package collect

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/half-life/core/internal/cg"
	"github.com/mide-clp/half-life/core/internal/quota"
)

// KnownVenues are the Solana venues in CoinGecko's list that are
// launchpads, with the name readers know them by (read 5 Dec 2026). A
// venue not here is a launchpad when its id or name says so (LaunchRule).
var KnownVenues = map[string]string{
	"pump-fun": "pump.fun", "letsbonk-fun": "LetsBonk", "meteora-dbc": "Meteora DBC", "raydium-launchlab": "LaunchLab",
	"moonshot": "Moonshot", "boop-fun": "Boop", "bags-fm": "Bags", "heaven": "Heaven", "moonit": "Moonit",
	"stonkfun": "Stonk", "daos-fun": "Daos.fun", "virtuals-solana": "Virtuals", "wavebreak": "Wavebreak",
	"token-mill": "Token Mill", "printr-v2": "Printr", "zora": "Zora", "clanker-solana": "Clanker",
	"easya-kickstart": "EasyA Kickstart", "memefun": "Meme.fun", "metadao": "MetaDAO",
}

// NotLaunchpads are venues in the list that trade tokens made elsewhere.
var NotLaunchpads = map[string]bool{
	"raydium": true, "orca": true, "raydium-clmm": true, "fluxbeam": true, "meteora": true, "dexlab": true,
	"pumpswap": true, "saros-amm": true, "byreal": true, "pancakeswap-v3-solana": true, "meteora-damm-v2": true,
	"saros-dlmm": true, "defituna": true, "humidifi": true, "manifest": true, "zerofi": true, "hadron": true,
	"jup-lend-amm": true, "deepswap": true, "meteora-dlmm-pro": true,
}

var launchWords = regexp.MustCompile(`(?i)(\.fun|-fun|launch|pad|kickstart|studio|mill|curve|bonding|pump|bonk|meme|moon)`)

// LaunchRule says whether a venue is a launchpad, and why.
func LaunchRule(id, name string) (bool, string) {
	if _, ok := KnownVenues[id]; ok {
		return true, "a known launchpad"
	}
	if NotLaunchpads[id] {
		return false, "trades tokens made elsewhere"
	}
	if launchWords.MatchString(id + " " + name) {
		return true, "its name says it launches tokens"
	}
	return false, "nothing says it launches tokens"
}

// Keyed are the shared venues whose pools name the launchpad that made
// them on Solana: the pool account's owner program, where its base mint
// sits (to check the layout on every read) and where the key sits. Both
// were read from real pools on 5 Dec 2026 (359 Meteora DBC and 41 LaunchLab
// pools: every base mint at its offset).
var Keyed = map[string]struct {
	Program       string
	MintAt, KeyAt int
}{
	"meteora-dbc":       {"dbcij3LWUppWqq96dh6gJWwBifmcGfLSB5D4DuSMaqN", 136, 72},  // VirtualPool.config
	"raydium-launchlab": {"LanMV9sAd7wArD4vJFi2qDdfnVhFxYSUg6eADduJ3uj", 205, 173}, // PoolState.platform_config
}

// KnownKeys are keys named from outside the chain, each checked against
// real pools before it is added. None yet: the Meteora DBC partners read on
// 5 Dec 2026 (Bags, Boop, Heaven and others) have venues of their own in
// CoinGecko's list, and no DBC config's tokens share a mint suffix.
var KnownKeys = map[string]map[string]string{}

// SuffixNames name a key whose tokens' mints end the same way.
var SuffixNames = map[string]string{"bags": "Bags", "boop": "Boop", "jups": "Jupiter Studio", "bonk": "BONK", "moon": "Moonit"}

// Naming thresholds: a key is named only after this many of its pools were
// read, and a suffix only when nearly all of them share it.
const (
	NameMinPools  = 20
	SuffixShare   = 0.9
	keysLoop      = "launchpads.keys"
	keysRPCPerDay = 3000
)

// current is the launchpad list in use: the configured five until the
// table has been read, then every active row.
var current atomic.Pointer[[]Pad]

func padList() []Pad {
	if p := current.Load(); p != nil {
		return *p
	}
	return Pads
}

// RefreshPads reads the active launchpads into the list discovery uses.
func (d *Deps) RefreshPads(ctx context.Context) error {
	rows, err := d.DB.Query(ctx, `select id, name, dex_ids, coalesce(venue, dex_ids[1]), coalesce(chain_keys, '{}'), separable, coalesce(note, '')
		from launchpads where coalesce(active, true) order by coalesce(origin, 'configured') <> 'configured', coalesce(pools_day, 0) desc, id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var out []Pad
	for rows.Next() {
		var p Pad
		var venue string
		if err := rows.Scan(&p.ID, &p.Name, &p.Dexes, &venue, &p.Keys, &p.Separable, &p.Note); err != nil {
			return err
		}
		if len(p.Dexes) == 0 || p.Dexes[0] != venue {
			p.Dexes = append([]string{venue}, p.Dexes...)
		}
		p.Other = strings.HasSuffix(p.ID, "-other")
		for _, c := range Pads {
			if c.ID == p.ID {
				p.Cats, p.MintSuffix = c.Cats, c.MintSuffix
			}
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	// the configured launchpads first, in the map's order
	rank := func(id string) int {
		if i := slices.IndexFunc(Pads, func(p Pad) bool { return p.ID == id }); i >= 0 {
			return i
		}
		return len(Pads)
	}
	sort.SliceStable(out, func(i, j int) bool { return rank(out[i].ID) < rank(out[j].ID) })
	if len(out) > 0 {
		current.Store(&out)
	}
	return nil
}

// discover files every venue in the list, adds a launchpad for each
// launchpad venue that has none, and counts each one's new pools in the last
// day (one page; 20 means 20 or more), so a venue with none is not read.
func (d *Deps) discover(ctx context.Context, venues []cg.Named) error {
	at := d.now()
	for _, v := range venues {
		lp, why := LaunchRule(v.ID, v.Name)
		if _, err := d.DB.Exec(ctx, `insert into venues_seen (dex_id, name, first_seen, launchpad, why) values ($1, $2, $3, $4, $5)
			on conflict (dex_id) do update set name = excluded.name, launchpad = excluded.launchpad, why = excluded.why`, v.ID, v.Name, at, lp, why); err != nil {
			return err
		}
		if !lp {
			continue
		}
		var n int
		if err := d.DB.QueryRow(ctx, `select count(*) from launchpads where coalesce(venue, dex_ids[1]) = $1`, v.ID).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			continue
		}
		name := KnownVenues[v.ID]
		if name == "" {
			name = v.Name
		}
		if _, err := d.DB.Exec(ctx, `insert into launchpads (id, name, dex_ids, category_ids, separable, note, venue, origin, added_at)
			values ($1, $2, array[$1], '{}', true, $3, $1, 'venue list', $4) on conflict (id) do nothing`,
			v.ID, name, fmt.Sprintf("Found in CoinGecko's list of Solana venues on %s.", at.Format("2 January 2006")), at); err != nil {
			return err
		}
	}
	// activity: one page of the last day's new pools on each launchpad venue
	c := d.CG.For("launchpads.map")
	rows, err := d.DB.Query(ctx, `select id, coalesce(venue, dex_ids[1]) from launchpads where id not like '%-other' and coalesce(origin, 'configured') <> 'on chain'`)
	if err != nil {
		return err
	}
	type pv struct{ id, venue string }
	var pads []pv
	for rows.Next() {
		var x pv
		if rows.Scan(&x.id, &x.venue) == nil {
			pads = append(pads, x)
		}
	}
	rows.Close()
	for _, p := range pads {
		ps, _, _, err := c.Megafilter(ctx, cg.Window{Dex: p.venue, From: at.Add(-24 * time.Hour), To: at, Page: 1}, at)
		if err != nil {
			if stopping(err) {
				return err
			}
			continue
		}
		k := 0
		for _, x := range ps {
			if x.Dex == "" || x.Dex == p.venue {
				k++
			}
		}
		// a configured launchpad stays on even on a quiet day
		if _, err := d.DB.Exec(ctx, `update launchpads set pools_day = $2, active = (coalesce(origin, 'configured') = 'configured' or $2 > 0) or id like '%-other'
			where coalesce(venue, dex_ids[1]) = $1 and coalesce(origin, 'configured') <> 'on chain'`, p.venue, k); err != nil {
			return err
		}
	}
	return nil
}

// poolKeys gives the key of each pool on a keyed venue: from pool_keys, else
// read from Solana (up to 100 accounts a call) and stored. A pool whose
// account cannot be read, or does not match the layout, has no key.
func (d *Deps) poolKeys(ctx context.Context, venue string, pools []cg.Pool) (map[string]string, error) {
	k, ok := Keyed[venue]
	out := map[string]string{}
	if !ok || len(pools) == 0 {
		return out, nil
	}
	addrs := make([]string, 0, len(pools))
	mints := map[string]string{}
	for _, p := range pools {
		addrs = append(addrs, p.Address)
		mints[p.Address] = p.BaseMint
	}
	rows, err := d.DB.Query(ctx, `select pool_address, coalesce(key, '') from pool_keys where pool_address = any($1)`, addrs)
	if err != nil {
		return nil, err
	}
	known := map[string]bool{}
	for rows.Next() {
		var a, key string
		if rows.Scan(&a, &key) == nil {
			known[a] = true
			if key != "" {
				out[a] = key
			}
		}
	}
	rows.Close()
	var need []string
	for _, a := range addrs {
		if !known[a] {
			need = append(need, a)
		}
	}
	if len(need) == 0 || d.Chain == nil {
		return out, nil
	}
	rpc := d.Chain()
	if rpc == nil {
		return out, nil
	}
	at := d.now()
	for i := 0; i < len(need); i += 100 {
		batch := need[i:min(i+100, len(need))]
		if err := quota.Must(ctx, d.DB, "rpc-"+keysLoop, keysRPCPerDay); err != nil {
			return out, err
		}
		accs, err := multipleAccounts(ctx, rpc, batch)
		if err != nil {
			return out, err
		}
		for j, a := range batch {
			key := ""
			if acc := accs[j]; acc != nil && acc.Owner == k.Program && len(acc.Data) >= k.MintAt+32 {
				if mint := wallet.Base58Encode(acc.Data[k.MintAt : k.MintAt+32]); mint == mints[a] {
					key = wallet.Base58Encode(acc.Data[k.KeyAt : k.KeyAt+32])
				}
			}
			var kp *string
			if key != "" {
				kp = &key
				out[a] = key
			}
			if _, err := d.DB.Exec(ctx, `insert into pool_keys (pool_address, venue, key, read_at) values ($1, $2, $3, $4)
				on conflict (pool_address) do nothing`, a, venue, kp, at); err != nil {
				return out, err
			}
		}
	}
	return out, nil
}

type account struct {
	Owner string
	Data  []byte
}

// multipleAccounts is one getMultipleAccounts read, base64.
func multipleAccounts(ctx context.Context, rpc *wallet.Client, addrs []string) ([]*account, error) {
	var res struct {
		Value []*struct {
			Owner string   `json:"owner"`
			Data  []string `json:"data"`
		} `json:"value"`
	}
	if err := solana.wait(ctx); err != nil {
		return nil, err
	}
	if err := rpc.Call(ctx, "getMultipleAccounts", []any{addrs, map[string]string{"encoding": "base64"}}, &res); err != nil {
		return nil, err
	}
	if len(res.Value) != len(addrs) {
		return nil, fmt.Errorf("getMultipleAccounts: %d values for %d accounts", len(res.Value), len(addrs))
	}
	out := make([]*account, len(addrs))
	for i, v := range res.Value {
		if v == nil || len(v.Data) == 0 {
			continue
		}
		b, err := base64.StdEncoding.DecodeString(v.Data[0])
		if err != nil {
			continue
		}
		out[i] = &account{Owner: v.Owner, Data: b}
	}
	return out, nil
}

// KeyPad picks the launchpad for a pool on a keyed venue from its key: the
// pad that holds the key, else the venue's Other pad, else the pad that
// holds no key (the venue before any key was named). "" when the key is
// unknown and the venue has been split, so the pool is not taken.
func (v Venue) KeyPad(key string, known bool) string {
	other, base := "", ""
	for _, p := range v.Pads {
		if key != "" && slices.Contains(p.Keys, key) {
			return p.ID
		}
		if p.Other {
			other = p.ID
		} else if len(p.Keys) == 0 && base == "" {
			base = p.ID
		}
	}
	if other == "" {
		return base
	}
	if !known {
		return ""
	}
	return other
}

var cleanName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 .&'-]{1,30}$`)

func cstr(b []byte) string {
	if i := slices.Index(b, 0); i >= 0 {
		b = b[:i]
	}
	return strings.TrimSpace(string(b))
}

func slug(s string) string {
	s = strings.ToLower(s)
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-")
}

// NameKeys names the keys on keyed venues that have enough pools, then
// files every launch on those venues under its launchpad:
//   - a LaunchLab platform by the name and website its own account holds on
//     Solana ("Raydium" is LaunchLab's own site), when the name is plain and
//     the website is a web address;
//   - any key by KnownKeys, or by a mint suffix nearly all its tokens share.
//
// A key that cannot be named goes to "Other on <venue>". It reads keys for
// launches stored before the split too (up to 6,000 a venue a run).
func (d *Deps) NameKeys(ctx context.Context) error {
	// keys for launches on keyed venues that have none yet
	for venue := range Keyed {
		rows, err := d.DB.Query(ctx, `select l.first_pool, l.base_mint from launches l join launchpads p on p.id = l.launchpad_id
			where coalesce(p.venue, p.dex_ids[1]) = $1 and not exists (select 1 from pool_keys k where k.pool_address = l.first_pool)
			order by l.born_at desc limit 6000`, venue)
		if err != nil {
			return err
		}
		var ps []cg.Pool
		for rows.Next() {
			var p cg.Pool
			if rows.Scan(&p.Address, &p.BaseMint) == nil {
				ps = append(ps, p)
			}
		}
		rows.Close()
		if _, err := d.poolKeys(ctx, venue, ps); err != nil {
			return err
		}
	}
	at := d.now()
	for venue := range Keyed {
		type ks struct {
			key   string
			n     int
			mints []string
		}
		rows, err := d.DB.Query(ctx, `select k.key, count(*), array_agg(l.base_mint) from pool_keys k join launches l on l.first_pool = k.pool_address
			where k.venue = $1 and k.key is not null group by 1 having count(*) >= $2`, venue, NameMinPools)
		if err != nil {
			return err
		}
		var keys []ks
		for rows.Next() {
			var x ks
			if rows.Scan(&x.key, &x.n, &x.mints) == nil {
				keys = append(keys, x)
			}
		}
		rows.Close()
		sort.Slice(keys, func(i, j int) bool { return keys[i].n > keys[j].n })
		named := map[string]string{} // key -> name
		for _, x := range keys {
			if n := KnownKeys[venue][x.key]; n != "" {
				named[x.key] = n
				continue
			}
			suf := map[string]int{}
			for _, m := range x.mints {
				if len(m) >= 4 {
					suf[strings.ToLower(m[len(m)-4:])]++
				}
			}
			for s, n := range suf {
				if SuffixNames[s] != "" && float64(n) >= SuffixShare*float64(x.n) {
					named[x.key] = SuffixNames[s]
				}
			}
			if venue != "raydium-launchlab" || named[x.key] != "" {
				continue
			}
			name, web, err := d.platformName(ctx, x.key, at)
			if err != nil {
				return err
			}
			if u, err := url.Parse(web); err == nil && u.Scheme == "https" && strings.Contains(u.Host, ".") && cleanName.MatchString(name) {
				named[x.key] = name
			}
		}
		if len(named) == 0 {
			continue
		}
		base := ""
		_ = d.DB.QueryRow(ctx, `select id from launchpads where coalesce(venue, dex_ids[1]) = $1 and coalesce(origin, 'configured') = 'configured' limit 1`, venue).Scan(&base)
		vname := KnownVenues[venue]
		for key, name := range named {
			id := base
			if !(venue == "raydium-launchlab" && name == "Raydium") {
				id = venue + "-" + slug(name)
			}
			if id != base {
				if _, err := d.DB.Exec(ctx, `insert into launchpads (id, name, dex_ids, category_ids, separable, note, venue, origin, added_at)
					select $1, $2, dex_ids, '{}', true, $3, $4, 'on chain', $5 from launchpads where id = $6 on conflict (id) do nothing`,
					id, name, fmt.Sprintf("Built on %s; told apart on Solana by the account its pools name.", vname), venue, at, base); err != nil {
					return err
				}
			}
			if _, err := d.DB.Exec(ctx, `update launchpads set chain_keys = array(select distinct unnest(coalesce(chain_keys, '{}') || array[$2::text])) where id = $1`, id, key); err != nil {
				return err
			}
		}
		other := venue + "-other"
		if _, err := d.DB.Exec(ctx, `insert into launchpads (id, name, dex_ids, category_ids, separable, note, venue, origin, added_at)
			select $1, $2, dex_ids, '{}', true, $3, $4, 'on chain', $5 from launchpads where id = $6 on conflict (id) do nothing`,
			other, "Other on "+vname, fmt.Sprintf("Launchpads on %s whose account on Solana does not name them.", vname), venue, at, base); err != nil {
			return err
		}
		// file every launch on the venue under the pad its key names; one whose
		// account is gone (or could not be read) goes to Other
		if _, err := d.DB.Exec(ctx, `update launches l set launchpad_id = coalesce(
				(select p.id from launchpads p where coalesce(p.venue, p.dex_ids[1]) = $1 and k.key = any(coalesce(p.chain_keys, '{}')) limit 1), $2)
			from pool_keys k where k.pool_address = l.first_pool and k.venue = $1
				and l.launchpad_id in (select id from launchpads where coalesce(venue, dex_ids[1]) = $1)`, venue, other); err != nil {
			return err
		}
		if err := d.resplit(ctx, venue); err != nil {
			return err
		}
	}
	return d.RefreshPads(ctx)
}

// platformName reads a LaunchLab platform account's name and website once.
// The layout was read from four real accounts on 5 Dec 2026: the name at
// byte 112 (64 bytes), the website at 176 (256 bytes).
func (d *Deps) platformName(ctx context.Context, key string, at time.Time) (string, string, error) {
	var name, web *string
	if err := d.DB.QueryRow(ctx, `select name, web from chain_names where venue = 'raydium-launchlab' and key = $1`, key).Scan(&name, &web); err == nil {
		return deref(name), deref(web), nil
	}
	if d.Chain == nil || d.Chain() == nil {
		return "", "", nil
	}
	if err := quota.Must(ctx, d.DB, "rpc-"+keysLoop, keysRPCPerDay); err != nil {
		return "", "", err
	}
	accs, err := multipleAccounts(ctx, d.Chain(), []string{key})
	if err != nil {
		return "", "", err
	}
	n, w := "", ""
	if a := accs[0]; a != nil && a.Owner == Keyed["raydium-launchlab"].Program && len(a.Data) >= 176+256 {
		n, w = cstr(a.Data[112:176]), cstr(a.Data[176:432])
	}
	_, err = d.DB.Exec(ctx, `insert into chain_names (venue, key, name, web, read_at) values ('raydium-launchlab', $1, $2, $3, $4)
		on conflict (venue, key) do nothing`, key, n, w, at)
	return n, w, err
}

// resplit shares each of the venue's read slots among its launchpads by
// the launches each took in it, as a new read would (padEstimate), so a
// launchpad split off later counts the minutes its older launches were
// read in.
func (d *Deps) resplit(ctx context.Context, venue string) error {
	_, err := d.DB.Exec(ctx, `with pads as (select id from launchpads where coalesce(venue, dex_ids[1]) = $1),
		s as (select slot_start, source, max(slot_minutes) slot_minutes, max(pages_read) pages_read, bool_and(read_to_end) read_to_end,
				min(oldest_taken_at) oldest_taken_at, max(resp_hashes) resp_hashes, max(read_at) read_at,
				sum(pools_estimated) est, sum(pools_taken) taken
			from read_slots where launchpad_id in (select id from pads) group by 1, 2),
		n as (select l.launchpad_id, l.slot_start, count(*) k from launches l where l.launchpad_id in (select id from pads) group by 1, 2),
		t as (select slot_start, sum(k) total from n group by 1)
		insert into read_slots (launchpad_id, slot_start, source, pages_read, pools_taken, read_to_end, oldest_taken_at, resp_hashes, read_at, pools_estimated, slot_minutes)
		select p.id, s.slot_start, s.source, s.pages_read, coalesce(n.k, 0), s.read_to_end, s.oldest_taken_at, s.resp_hashes, s.read_at,
			case when s.est is null or t.total is null then null else round(s.est * coalesce(n.k, 0)::numeric / t.total)::int end, s.slot_minutes
		from s cross join pads p
		left join t on t.slot_start = s.slot_start
		left join n on n.launchpad_id = p.id and n.slot_start = s.slot_start
		on conflict (launchpad_id, slot_start, source) do update set pools_taken = excluded.pools_taken,
			pools_estimated = coalesce(excluded.pools_estimated, read_slots.pools_estimated)`, venue)
	return err
}

// Resplit shares every shared venue's read slots among its launchpads
// again, so each slot's count is the launches its launchpad holds.
func (d *Deps) Resplit(ctx context.Context) error {
	for venue := range Keyed {
		if err := d.resplit(ctx, venue); err != nil {
			return err
		}
	}
	return nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

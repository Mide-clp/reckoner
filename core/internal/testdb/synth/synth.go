// Package synth makes the synthetic recording set: a made-up population
// of Solana launches with readings, checks, sectors and context, in the
// same format as a real recording. It is labelled "Synthetic data" on every
// screen and is never presented as recorded or live. Every address in it is
// random; none belongs to anyone.
package synth

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"sort"
	"strings"
	"time"

	"github.com/mide-clp/half-life/core/internal/lifetable"
	"github.com/mide-clp/half-life/core/internal/store"
)

// Config shapes a set.
type Config struct {
	Seed  uint64
	AsOf  time.Time // the set's "now"
	Weeks int       // weeks of launches before AsOf
	Scale float64   // multiplies launches per hour
}

// Default is the set shipped in fixtures/synthetic.
var Default = Config{Seed: 20261202, AsOf: time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC), Weeks: 5, Scale: 1}

type pad struct {
	ID, Name  string
	Dexes     []string
	Cats      []string
	Separable bool
	Note      string
	PerHour   float64
	R1Median  float64 // median reserve at 1 h, USD
	Drift     float64 // mean log change per reading
	Collapse  float64 // chance per reading of one large removal
	Covered   bool    // venue reports liquidity events
	GradDex   string
	GradAt    float64 // reserve at which it graduates
	Token2022 float64
	Births    float64 // true births per hour; the sampler keeps the newest 100
}

var pads = []pad{
	{"pump-fun", "pump.fun", []string{"pump-fun", "pumpswap"}, []string{"pump-fun"}, true, "", 7, 4200, -0.95, 0.10, true, "pumpswap", 30000, 0, 900},
	{"letsbonk", "LetsBonk", []string{"raydium-launchlab"}, []string{"letsbonk-fun-ecosystem"}, true,
		"Shares the Raydium LaunchLab venue; told apart by its CoinGecko category.", 2.5, 5200, -0.8, 0.09, false, "raydium-cpmm", 30000, 0.02, 280},
	{"meteora-dbc", "Meteora DBC", []string{"meteora-dbc", "meteora-damm-v2"}, nil, true, "", 1.8, 6500, -0.6, 0.07, true, "meteora-damm-v2", 40000, 0.15, 130},
	{"raydium-launchlab", "LaunchLab", []string{"raydium-launchlab", "raydium-cpmm"}, nil, true,
		"LaunchLab launches not made through LetsBonk.", 1.2, 5000, -0.75, 0.08, false, "raydium-cpmm", 30000, 0.05, 60},
	{"moonshot", "Moonshot", []string{"moonshot"}, nil, true, "", 0.15, 4500, -0.7, 0.08, false, "meteora-damm-v2", 30000, 0, 5},
}

var sectors = []struct {
	ID, Name string
	Cats     []string
	Share    float64 // of launches
	Cap      float64
}{
	{"solana-meme", "Memes", []string{"solana-meme-coins"}, 0.62, 9e9},
	{"ai-agents", "AI agents", []string{"ai-agents"}, 0.09, 3.2e9},
	{"depin", "DePIN", []string{"depin"}, 0.03, 2.5e9},
	{"gaming", "Gaming", []string{"gaming"}, 0.03, 1.1e9},
	{"defi", "DeFi", []string{"solana-defi"}, 0.02, 6e9},
	{"pumpfun-ecosystem", "pump.fun ecosystem", []string{"pump-fun"}, 0.05, 1.6e9},
}

const b58 = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"

type gen struct {
	r     *rand.Rand
	cfg   Config
	resps map[string]map[string]any
}

func (g *gen) addr(suffix string) string {
	n := 44 - len(suffix)
	b := make([]byte, n)
	for i := range b {
		b[i] = b58[g.r.IntN(len(b58))]
	}
	return string(b) + suffix
}

func (g *gen) sig() string {
	b := make([]byte, 88)
	for i := range b {
		b[i] = b58[g.r.IntN(len(b58))]
	}
	return string(b)
}

// resp registers a synthetic answer fingerprint for a key-free URL.
func (g *gen) resp(url string, at time.Time, bytes int) string {
	sum := sha256.Sum256([]byte("synthetic|" + url + "|" + at.UTC().Format(time.RFC3339)))
	h := hex.EncodeToString(sum[:])
	if _, ok := g.resps[h]; !ok {
		g.resps[h] = map[string]any{"hash": h, "url": url, "fetched_at": at.UTC(), "bytes": bytes, "kept": false}
	}
	return h
}

func (g *gen) norm() float64 { return g.r.NormFloat64() }

func ptr[T any](v T) *T { return &v }

func round(x float64, d int) float64 {
	p := math.Pow(10, float64(d))
	return math.Round(x*p) / p
}

// Make builds the set's tables as JSON arrays keyed by table name.
func Make(cfg Config) (map[string][]byte, store.Manifest) {
	g := &gen{r: rand.New(rand.NewPCG(cfg.Seed, cfg.Seed^0x9e3779b97f4a7c15)), cfg: cfg, resps: map[string]map[string]any{}}
	asOf := cfg.AsOf.UTC()
	start := asOf.Truncate(24*time.Hour).AddDate(0, 0, -7*cfg.Weeks)
	out := map[string][]any{}
	add := func(t string, row any) { out[t] = append(out[t], row) }

	for _, p := range pads {
		h := g.resp("https://pro-api.coingecko.com/api/v3/onchain/networks/solana/dexes", asOf.Truncate(24*time.Hour).Add(5*time.Minute), 4200)
		add("launchpads", map[string]any{"id": p.ID, "name": p.Name, "dex_ids": p.Dexes, "category_ids": orEmpty(p.Cats),
			"separable": p.Separable, "note": p.Note, "read_at": asOf.Truncate(24 * time.Hour).Add(5 * time.Minute), "resp_hash": h})
	}
	for _, s := range sectors {
		add("sectors", map[string]any{"id": s.ID, "name": s.Name, "category_ids": s.Cats, "onchain_category_ids": s.Cats})
	}

	// SOL price and mood by day.
	sol := 236.0
	solByDay := map[string]float64{}
	var days []time.Time
	for d := start.AddDate(0, 0, -30); !d.After(asOf); d = d.AddDate(0, 0, 1) {
		days = append(days, d)
		sol = sol * math.Exp(0.025*g.norm()-0.002)
		solByDay[d.Format("2006-01-02")] = round(sol, 2)
		h := g.resp("https://pro-api.coingecko.com/api/v3/coins/solana/market_chart?days=1&vs_currency=usd", d.Add(15*time.Minute), 9000)
		add("sol_price_daily", map[string]any{"day": d.Format("2006-01-02"), "usd": round(sol, 2), "resp_hash": h})
	}

	// Category snapshots, a random walk per sector.
	caps := map[string]float64{}
	for _, s := range sectors {
		caps[s.ID] = s.Cap
	}
	for _, d := range days {
		h := g.resp("https://pro-api.coingecko.com/api/v3/coins/categories", d.Add(20*time.Minute), 180000)
		for i, s := range sectors {
			drift := []float64{0.006, 0.012, -0.004, -0.008, 0.001, 0.003}[i]
			caps[s.ID] *= math.Exp(drift + 0.035*g.norm())
			add("category_snapshots", map[string]any{"day": d.Format("2006-01-02"), "category_id": s.ID, "name": s.Name,
				"market_cap": math.Round(caps[s.ID]), "volume_24h": math.Round(caps[s.ID] * (0.06 + 0.04*g.r.Float64())),
				"taken_at": d.Add(20 * time.Minute), "resp_hash": h})
		}
	}

	// Launches, hour by hour.
	var id int64
	newPerDay := map[string]int{}
	wallets := make([]string, 400)
	for i := range wallets {
		wallets[i] = g.addr("")
	}
	for slot := start; slot.Add(time.Hour).Before(asOf); slot = slot.Add(time.Hour) {
		hourOfDay := slot.Hour()
		dayFactor := 0.7 + 0.6*math.Sin(float64(hourOfDay-8)/24*2*math.Pi)*0.5 + 0.3
		for _, p := range pads {
			lambda := p.PerHour * cfg.Scale * dayFactor
			k := poisson(g.r, lambda)
			if k > 100 {
				k = 100
			}
			pageURL := fmt.Sprintf("https://pro-api.coingecko.com/api/v3/onchain/pools/megafilter?networks=solana&dexes=%s&sort=pool_created_at_desc&pool_created_hour_min=%d&pool_created_hour_max=%d&page=1",
				p.Dexes[0], slot.Unix(), slot.Add(time.Hour).Unix())
			slotHash := g.resp(pageURL, slot.Add(70*time.Minute), 2000+k*1800)
			// The sampler keeps the newest 100 of the hour, so on a busy
			// launchpad it covers only the hour's last minutes.
			trueBirths := p.Births * dayFactor * (0.8 + 0.4*g.r.Float64())
			cover := time.Hour
			readToEnd := trueBirths <= 100
			if !readToEnd {
				cover = time.Duration(float64(time.Hour) * 100 / trueBirths)
			}
			var births []time.Time
			for i := 0; i < k; i++ {
				births = append(births, slot.Add(time.Hour-time.Duration(g.r.Int64N(int64(cover)))))
			}
			sort.Slice(births, func(i, j int) bool { return births[i].After(births[j]) })
			var oldest any = slot.Add(time.Hour - cover)
			if k > 0 && readToEnd {
				oldest = births[k-1]
			}
			add("sample_slots", map[string]any{"launchpad_id": p.ID, "slot_start": slot, "source": "sampler", "pages_read": 1,
				"pools_taken": k, "read_to_end": readToEnd, "oldest_taken_at": oldest, "resp_hashes": []string{slotHash}, "read_at": slot.Add(70 * time.Minute)})
			newPerDay[slot.Format("2006-01-02")] += k
			for _, born := range births {
				id++
				g.launch(id, p, born, slot, slotHash, asOf, add, wallets, solByDay)
			}
		}
	}

	// Mood: fear and greed, SOL price and its 7-day change, new pools.
	fg := 48.0
	for i, d := range days {
		key := d.Format("2006-01-02")
		fg = math.Max(8, math.Min(92, fg+6*g.norm()))
		var ch any
		if i >= 7 {
			prev := solByDay[days[i-7].Format("2006-01-02")]
			ch = round(solByDay[key]/prev-1, 4)
		}
		h1 := g.resp("https://pro-api.coingecko.com/api/v3/global/fear_and_greed_chart?days=1", d.Add(25*time.Minute), 900)
		add("market_mood", map[string]any{"day": key, "fear_greed": int(math.Round(fg)), "sol_usd": solByDay[key],
			"sol_change_7d": ch, "new_pools": newPerDay[key], "resp_hashes": []string{h1}})
	}

	var rs []any
	keys := make([]string, 0, len(g.resps))
	for k := range g.resps {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		rs = append(rs, g.resps[k])
	}
	out["responses"] = rs

	files := map[string][]byte{}
	m := store.Manifest{Kind: "synthetic", RecordedOn: asOf.Format("2006-01-02"), AsOf: asOf,
		Note: "Synthetic data made by `half-life synth` with a fixed seed. Not recorded from CoinGecko; every address is random.",
		Rows: map[string]int{}}
	for _, t := range store.RecordedTables {
		rows := out[t.Name]
		if rows == nil {
			rows = []any{}
		}
		b, _ := json.Marshal(rows)
		files[t.Name] = b
		m.Rows[t.Name] = len(rows)
	}
	return files, m
}

func orEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func poisson(r *rand.Rand, lambda float64) int {
	l, k, p := math.Exp(-lambda), 0, 1.0
	for {
		p *= r.Float64()
		if p <= l {
			return k
		}
		k++
	}
}

// launch makes one launch and everything read about it.
func (g *gen) launch(id int64, p pad, born, slot time.Time, slotHash string, asOf time.Time, add func(string, any), wallets []string, solByDay map[string]float64) {
	suffix := ""
	if p.ID == "pump-fun" {
		suffix = "pump"
	} else if p.ID == "letsbonk" {
		suffix = "bonk"
	}
	mint := g.addr(suffix)
	pool := g.addr("")
	name, symbol := g.tokenName()

	// Safety checks at birth on a 35% subsample; a failed check makes a
	// collapse likelier.
	risk := 1.0
	type check struct {
		id, outcome, reason, source, claim string
		value, threshold                   any
	}
	var checks []check
	if g.r.Float64() < 0.35 {
		cnr := func() bool { return g.r.Float64() < 0.04 }
		mk := func(id string, failP float64, src, claim string, val func(bool) (any, any)) {
			if cnr() {
				checks = append(checks, check{id, "could_not_run", "the reading did not answer", src, claim, nil, nil})
				return
			}
			fail := g.r.Float64() < failP
			v, th := val(fail)
			o := "pass"
			if fail {
				o, risk = "fail", risk*1.6
			}
			checks = append(checks, check{id, o, "", src, claim, v, th})
		}
		none := func(bool) (any, any) { return nil, nil }
		mk("mint_authority", map[bool]float64{true: 0.0, false: 0.04}[p.ID == "pump-fun"], "rpc", "The creator cannot mint more of the token", none)
		mk("freeze_authority", map[bool]float64{true: 0.0, false: 0.03}[p.ID == "pump-fun"], "rpc", "The creator cannot freeze holders' tokens", none)
		mk("token_extensions", p.Token2022, "rpc", "The token uses no risky Token-2022 extensions", none)
		mk("top10_concentration", 0.28, "coingecko", "The ten largest holders hold 30% or less", func(f bool) (any, any) {
			if f {
				return round(0.3+0.5*g.r.Float64(), 4), 0.3
			}
			return round(0.08+0.2*g.r.Float64(), 4), 0.3
		})
		mk("dev_held_share", 0.16, "coingecko", "The creator holds 10% or less", func(f bool) (any, any) {
			if f {
				return round(0.1+0.4*g.r.Float64(), 4), 0.1
			}
			return round(0.1*g.r.Float64(), 4), 0.1
		})
	}

	// The reserve path at the six ages.
	r := p.R1Median * math.Exp(0.9*g.norm())
	if g.r.Float64() < 0.04 {
		r *= 6 // a strong start
	}
	price := 0.0000045 * math.Exp(0.4*g.norm())
	runner := g.r.Float64() < 0.012
	graduatedAt := (*time.Time)(nil)
	curPool, curDex := pool, p.Dexes[0]
	dead := false
	var listed bool
	var events []map[string]any
	birthInfo := g.resp("https://pro-api.coingecko.com/api/v3/onchain/networks/solana/tokens/"+mint+"/info", born.Add(70*time.Minute), 2100)

	lrow := map[string]any{"id": id, "base_mint": mint, "launchpad_id": p.ID, "first_pool": pool, "current_pool": pool,
		"born_at": born, "slot_start": slot, "source": "sampler", "graduated_at": nil, "coingecko_coin_id": nil,
		"name": name, "symbol": symbol, "first_seen_at": slot.Add(70 * time.Minute), "birth_resp_hash": slotHash}
	add("launches", lrow)
	add("launch_pools", map[string]any{"launch_id": id, "pool_address": pool, "dex_id": p.Dexes[0], "role": "first", "created_at": born})

	for i, a := range lifetable.Ages {
		due := born.Add(a.Dur)
		row := map[string]any{"launch_id": id, "age": a.Key, "due_at": due, "observed_at": nil, "pool_address": curPool,
			"price_usd": nil, "reserve_usd": nil, "reserve_sol": nil, "volume_24h_usd": nil, "swaps_24h": nil,
			"graduated": graduatedAt != nil, "status": "due", "resp_hash": nil}
		// the reading is taken a few minutes after it is due
		obs := due.Add(time.Duration(2+g.r.IntN(9)) * time.Minute)
		if obs.After(asOf) {
			add("observations", row)
			continue
		}
		if i > 0 {
			step := p.Drift*risk + 1.1*g.norm()
			if runner && i <= 3 {
				step = 1.3 + 0.3*g.norm()
			}
			if !dead && g.r.Float64() < p.Collapse*risk {
				removed := r * (0.9 + 0.09*g.r.Float64())
				if curDex == "pumpswap" || curDex == "meteora-damm-v2" {
					events = append(events, map[string]any{"pool_address": curPool, "tx_signature": g.sig(), "kind": "remove",
						"usd": round(removed, 2), "at": obs.Add(-time.Duration(g.r.IntN(int(a.Dur/2/time.Minute))+1) * time.Minute)})
				}
				r -= removed
			} else {
				r *= math.Exp(step)
			}
			price *= math.Exp(step*1.2 + 0.2*g.norm())
		}
		if r < 300 {
			dead = true
		}
		if dead {
			r = math.Min(r, 300) * math.Exp(-0.5*g.r.Float64())
		}
		if !dead && graduatedAt == nil && r > p.GradAt {
			t := obs.Add(-time.Duration(g.r.IntN(30)+1) * time.Minute)
			graduatedAt = &t
			newPool := g.addr("")
			add("launch_pools", map[string]any{"launch_id": id, "pool_address": newPool, "dex_id": p.GradDex, "role": "graduated", "created_at": t})
			curPool, curDex = newPool, p.GradDex
			row["pool_address"], row["graduated"] = curPool, true
		}
		status := "ok"
		if dead && r < 60 && g.r.Float64() < 0.5 {
			status = "missing"
		} else if g.r.Float64() < 0.008 {
			status = "late"
			obs = due.Add(a.Dur/10 + time.Duration(g.r.IntN(60)+5)*time.Minute)
			if obs.After(asOf) {
				obs = asOf
			}
		}
		batch := obs.Truncate(10 * time.Minute)
		h := g.resp(fmt.Sprintf("https://pro-api.coingecko.com/api/v3/onchain/networks/solana/pools/multi/batch-%d", batch.Unix()), batch, 60000)
		row["observed_at"], row["status"], row["resp_hash"] = obs, status, h
		if status != "missing" {
			swaps := 0
			if !dead || g.r.Float64() < 0.3 {
				swaps = poisson(g.r, math.Max(0.2, math.Min(400, r/150)))
			}
			solUSD := solByDay[obs.Format("2006-01-02")]
			row["reserve_usd"] = round(r, 2)
			if solUSD > 0 {
				row["reserve_sol"] = round(r/solUSD, 4)
			}
			row["price_usd"] = price
			row["swaps_24h"] = swaps
			row["volume_24h_usd"] = round(float64(swaps)*(20+60*g.r.Float64()), 2)
		}
		add("observations", row)
		// the events loop reads a covered pool after a reading under the highest floor
		if (curDex == "pumpswap" || curDex == "meteora-damm-v2") && (status == "missing" || r < 25000) && !obs.Add(20*time.Minute).After(asOf) {
			add("event_reads", map[string]any{"pool_address": curPool, "read_at": obs.Add(20 * time.Minute), "resp_hash": nil})
		}
		if a.Key == "7d" && r > 120000 && graduatedAt != nil && g.r.Float64() < 0.6 {
			listed = true
			lrow["listed_at"] = obs.Add(15 * time.Minute)
		}
	}
	for _, e := range events {
		add("liquidity_events", e)
	}
	// what is known only after the readings: graduation and listing
	if graduatedAt != nil {
		lrow["graduated_at"], lrow["current_pool"] = *graduatedAt, curPool
	}
	if listed {
		lrow["coingecko_coin_id"] = "synthetic-" + strings.ToLower(symbol)
	}
	for _, c := range checks {
		add("birth_checks", map[string]any{"launch_id": id, "check_id": c.id, "outcome": c.outcome, "reason": nz(c.reason),
			"value": c.value, "threshold": c.threshold, "claim": c.claim, "source": c.source, "read_at": born.Add(72 * time.Minute), "resp_hash": birthInfo})
	}
	// sectors from the token's categories at birth
	x := g.r.Float64()
	acc := 0.0
	for _, s := range sectors {
		acc += s.Share
		if x < acc {
			add("launch_sectors", map[string]any{"launch_id": id, "sector_id": s.ID, "read_at": born.Add(72 * time.Minute)})
			break
		}
	}
	// early buys on a 20% subsample: some wallets lean toward launches that last
	if g.r.Float64() < 0.2 && born.Add(time.Hour).Before(asOf) {
		nb := 2 + g.r.IntN(6)
		for i := 0; i < nb; i++ {
			w := wallets[g.r.IntN(len(wallets))]
			if !dead && g.r.Float64() < 0.5 {
				w = wallets[g.r.IntN(40)] // the first 40 wallets buy survivors more often
			}
			add("early_buys", map[string]any{"launch_id": id, "wallet": w, "tx_signature": g.sig(),
				"usd": round(20+400*g.r.Float64(), 2), "at": born.Add(time.Duration(g.r.IntN(55)+1) * time.Minute),
				"resp_hash": g.resp("https://pro-api.coingecko.com/api/v3/onchain/networks/solana/pools/"+pool+"/trades", born.Add(70*time.Minute), 30000)})
		}
	}
}

func nz(s string) any {
	if s == "" {
		return nil
	}
	return s
}

var syll = []string{"ba", "ko", "zu", "mi", "ra", "to", "ne", "fi", "lo", "xa", "pe", "du", "qi", "so", "ve", "ny", "gu", "ri"}
var nouns = []string{"Cat", "Frog", "Dog", "Bear", "Owl", "Moth", "Pig", "Duck", "Ape", "Fox", "Crab", "Goat"}

func (g *gen) tokenName() (string, string) {
	s := ""
	for i := 0; i < 2+g.r.IntN(2); i++ {
		s += syll[g.r.IntN(len(syll))]
	}
	name := string(s[0]-32) + s[1:] + " " + nouns[g.r.IntN(len(nouns))]
	sym := s
	if len(sym) > 6 {
		sym = sym[:6]
	}
	return name, toUpper(sym)
}

func toUpper(s string) string {
	b := []byte(s)
	for i := range b {
		if b[i] >= 'a' && b[i] <= 'z' {
			b[i] -= 32
		}
	}
	return string(b)
}

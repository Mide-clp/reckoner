package collect

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mide-clp/half-life/core/internal/cg"
	"github.com/mide-clp/half-life/core/internal/model"
	"github.com/mide-clp/half-life/core/internal/publish"
	"github.com/mide-clp/half-life/core/internal/quota"
	"github.com/mide-clp/half-life/core/internal/testdb"
)

type fakePool struct {
	addr, mint, dex string
	created         time.Time
	reserve         float64
	completed       bool
	migrated        string
}

// fakeCG is a CoinGecko stand-in holding a few pools.
type fakeCG struct {
	now      func() time.Time
	pages    []int // megafilter pages asked for
	bags     int
	mu       sync.Mutex
	pools    []fakePool
	cats     map[string][]string
	listed   map[string]string // mint -> CoinGecko coin id
	events   []string          // pools whose liquidity events were asked for
	failBags bool
	queries  []string
	calls    int
}

func (f *fakeCG) item(p fakePool) map[string]any {
	attrs := map[string]any{"address": p.addr, "name": "T" + p.mint + " / SOL", "pool_created_at": p.created.Format(time.RFC3339),
		"base_token_price_usd": "0.00001", "reserve_in_usd": strconv.FormatFloat(p.reserve, 'f', 2, 64),
		"volume_usd": map[string]any{"h24": "1000"}, "transactions": map[string]any{"h24": map[string]any{"buys": 10, "sells": 5}}}
	if p.completed {
		attrs["launchpad_details"] = map[string]any{"completed": true, "migrated_destination_pool_address": p.migrated}
	}
	return map[string]any{"id": "solana_" + p.addr, "attributes": attrs, "relationships": map[string]any{
		"base_token": map[string]any{"data": map[string]any{"id": "solana_" + p.mint}},
		"dex":        map[string]any{"data": map[string]any{"id": p.dex}}}}
}

func (f *fakeCG) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	path := strings.TrimPrefix(r.URL.Path, "/api/v3")
	q := r.URL.Query()
	data := []any{}
	switch {
	case strings.HasPrefix(path, "/onchain/wallets/") && strings.HasSuffix(path, "/balances"):
		f.bags++
		if f.failBags {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"id": "w", "type": "wallet", "attributes": map[string]any{
			"wallet_address": "W", "balances": []any{
				map[string]any{"address": "", "token_type": "native", "symbol": "SOL", "value_usd": "10"},
				map[string]any{"address": "MINTA", "token_type": "token", "symbol": "A", "name": "A coin", "value_usd": "12.5"},
			}}}})
		return
	case strings.HasSuffix(path, "/liquidity_events"):
		f.events = append(f.events, strings.TrimSuffix(strings.TrimPrefix(path, "/onchain/networks/solana/pools/"), "/liquidity_events"))
	case path == "/onchain/networks/solana/dexes":
		if q.Get("page") == "1" {
			for _, p := range Pads {
				for _, d := range p.Dexes {
					data = append(data, map[string]any{"id": d, "attributes": map[string]any{"name": d}})
				}
			}
		}
	case path == "/onchain/pools/megafilter":
		f.queries = append(f.queries, r.URL.RawQuery)
		// pools on the venue whose age in hours is within the bounds,
		// newest first, 20 to a page
		lo, _ := strconv.ParseFloat(q.Get("pool_created_hour_min"), 64)
		hi, _ := strconv.ParseFloat(q.Get("pool_created_hour_max"), 64)
		page, _ := strconv.Atoi(q.Get("page"))
		f.pages = append(f.pages, page)
		var list []fakePool
		for _, p := range f.pools {
			age := f.now().Sub(p.created).Hours()
			if p.dex == q.Get("dexes") && age >= lo && age <= hi {
				list = append(list, p)
			}
		}
		sort.SliceStable(list, func(i, j int) bool { return list[i].created.After(list[j].created) })
		for i := (page - 1) * cg.PageSize; i < len(list) && i < page*cg.PageSize; i++ {
			data = append(data, f.item(list[i]))
		}
	case strings.HasPrefix(path, "/onchain/networks/solana/pools/multi/"):
		want := strings.Split(strings.TrimPrefix(path, "/onchain/networks/solana/pools/multi/"), ",")
		for _, a := range want {
			for _, p := range f.pools {
				if p.addr == a && p.reserve >= 0 {
					data = append(data, f.item(p))
				}
			}
		}
	case strings.HasSuffix(path, "/info"):
		mint := strings.TrimSuffix(strings.TrimPrefix(path, "/onchain/networks/solana/tokens/"), "/info")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"attributes": map[string]any{
			"address": mint, "name": "Token " + mint, "symbol": "T" + mint, "categories": f.cats[mint], "gt_category_ids": f.cats[mint],
			"mint_authority": nil, "freeze_authority": nil, "holders": map[string]any{"distribution_percentage": map[string]any{"top_10": "45"}},
			"developer_holding_percentage": "2", "coingecko_coin_id": coinID(f.listed[mint])}}})
		return
	default:
		http.NotFound(w, r)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
}

func coinID(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func setup(t *testing.T) (*Deps, *fakeCG, *time.Time) {
	db := testdb.Open(t)
	f := &fakeCG{cats: map[string][]string{"L1bonk": {"letsbonk-fun-ecosystem"}, "L2": {"solana-meme-coins"}}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	c := cg.NewTest(srv.URL)
	now := time.Date(2026, 12, 1, 11, 10, 0, 0, time.UTC)
	d := &Deps{DB: db, CG: c, Now: func() time.Time { return now }}
	f.now = d.Now
	d.Wire()
	if err := d.Seed(context.Background()); err != nil {
		t.Fatal(err)
	}
	slot := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	f.pools = []fakePool{
		{"PA", "A", "pump-fun", slot.Add(20 * time.Minute), 9000, false, ""},
		{"PB", "B", "pump-fun", slot.Add(40 * time.Minute), 6000, false, ""},
		{"PC", "C", "pump-fun", slot.Add(50 * time.Minute), 7000, false, ""},
		{"PL1", "L1bonk", "letsbonk-fun", slot.Add(30 * time.Minute), 8000, false, ""},
		{"PL2", "L2", "raydium-launchlab", slot.Add(35 * time.Minute), 8000, false, ""},
		{"POLD", "OLD", "pump-fun", slot.Add(-5 * time.Minute), 8000, false, ""},
	}
	return d, f, &now
}

func count(t *testing.T, d *Deps, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := d.DB.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestSamplerReaderBirths(t *testing.T) {
	d, f, now := setup(t)
	ctx := context.Background()

	if err := d.MapLaunchpads(ctx); err != nil {
		t.Fatalf("map: %v", err)
	}
	if err := d.Sample(ctx); err != nil {
		t.Fatalf("sample: %v", err)
	}
	// slot 10:00 holds A, B, C on pump.fun L2 on LaunchLab and L1bonk on LetsBonk's venue;
	// OLD was born in the 09:00 slot, which the catch-up also reads
	if n := count(t, d, `select count(*) from launches`); n != 6 {
		t.Fatalf("launches = %d, want 6", n)
	}
	var pad string
	_ = d.DB.QueryRow(ctx, `select launchpad_id from launches where base_mint = 'L1bonk'`).Scan(&pad)
	if pad != "letsbonk" {
		t.Errorf("L1 pad = %q, want letsbonk (its own venue)", pad)
	}
	_ = d.DB.QueryRow(ctx, `select launchpad_id from launches where base_mint = 'L2'`).Scan(&pad)
	if pad != "raydium-launchlab" {
		t.Errorf("L2 pad = %q, want raydium-launchlab", pad)
	}
	if n := count(t, d, `select count(*) from observations`); n != 36 {
		t.Errorf("observations = %d, want 6 ages x 6 launches", n)
	}
	if n := count(t, d, `select count(*) from sample_slots where slot_start = '2026-12-01 10:00Z' and read_to_end`); n != 5 {
		t.Errorf("slots read to end at 10:00 = %d, want one per pad", n)
	}
	// the shared venue is told apart by the mint, with no token info call
	if n := count(t, d, `select count(*) from launches where info_read_at is not null`); n != 0 {
		t.Errorf("%d launches had token info read by the sampler", n)
	}
	for _, q := range f.queries {
		for _, bad := range []string{"volume", "liquidity", "reserve", "trend", "score"} {
			if strings.Contains(strings.ToLower(q), bad) {
				t.Errorf("sampler query mentions %s: %s", bad, q)
			}
		}
	}
	if n := count(t, d, `select count(*) from responses`); n == 0 {
		t.Error("answer fingerprints were not stored")
	}
	if n := count(t, d, `select coalesce(sum(calls), 0) from api_calls where host = 'coingecko-sampler'`); n == 0 {
		t.Error("sampler calls were not counted")
	}

	// idempotent: a second run reads nothing again
	calls := f.calls
	if err := d.Sample(ctx); err != nil {
		t.Fatal(err)
	}
	if f.calls != calls || count(t, d, `select count(*) from launches`) != 6 {
		t.Errorf("second run called %d times and changed launches", f.calls-calls)
	}

	// births: token info for every launch not yet read, checks on the subsample
	if err := d.Births(ctx); err != nil {
		t.Fatalf("births: %v", err)
	}
	if n := count(t, d, `select count(*) from launches where info_read_at is null and born_at > $1`, now.Add(-2*time.Hour)); n != 0 {
		t.Errorf("%d launches without token info", n)
	}
	// token info, and so sectors, only for the checks' subsample
	want := 0
	if InSubsample("L2", CheckSubPct) {
		want = 1
	}
	if n := count(t, d, `select count(*) from launch_sectors s join launches l on l.id = s.launch_id where l.base_mint = 'L2'`); n != want {
		t.Errorf("L2 sectors = %d, want %d", n, want)
	}

	for _, row := range []struct{ id, want string }{{"mint_authority", "pass"}, {"top10_concentration", "fail"}, {"token_extensions", "could_not_run"}} {
		var n, other int
		_ = d.DB.QueryRow(ctx, `select count(*) filter (where outcome = $2), count(*) filter (where outcome <> $2) from birth_checks where check_id = $1`, row.id, row.want).Scan(&n, &other)
		if other != 0 {
			t.Errorf("%s: %d results not %s", row.id, other, row.want)
		}
	}

	// readings at 1 hour: A graduates to PA2, C has vanished
	f.mu.Lock()
	f.pools[0].completed, f.pools[0].migrated = true, "PA2"
	f.pools = append(f.pools, fakePool{"PA2", "A", "pumpswap", now.Add(time.Minute), 31000, false, ""})
	f.pools[2].reserve = -1
	f.mu.Unlock()
	*now = time.Date(2026, 12, 1, 11, 44, 0, 0, time.UTC) // B is due at 11:40
	if err := d.Read(ctx); err != nil {
		t.Fatalf("read: %v", err)
	}
	*now = time.Date(2026, 12, 1, 11, 52, 0, 0, time.UTC) // C is due at 11:50
	if err := d.Read(ctx); err != nil {
		t.Fatalf("read: %v", err)
	}
	// C was not returned once: asked again before it is stored missing
	var st string
	_ = d.DB.QueryRow(ctx, `select o.status from observations o join launches l on l.id = o.launch_id where l.base_mint = 'C' and o.age = '1h'`).Scan(&st)
	if st != "due" {
		t.Errorf("C after one miss = %s, want due", st)
	}
	*now = time.Date(2026, 12, 1, 11, 54, 0, 0, time.UTC)
	if err := d.Read(ctx); err != nil {
		t.Fatalf("read: %v", err)
	}
	type obs struct {
		status, pool string
		reserve      *float64
		grad         bool
	}
	get := func(mint, age string) obs {
		var o obs
		_ = d.DB.QueryRow(ctx, `select o.status, o.pool_address, o.reserve_usd::float8, o.graduated from observations o join launches l on l.id = o.launch_id
			where l.base_mint = $1 and o.age = $2`, mint, age).Scan(&o.status, &o.pool, &o.reserve, &o.grad)
		return o
	}
	if o := get("A", "1h"); o.status != "late" || o.pool != "PA2" || o.reserve == nil || *o.reserve != 31000 || !o.grad {
		// A was due at 11:20; read at 11:44 is outside 10% of an hour
		t.Errorf("A 1h = %+v", o)
	}
	if o := get("B", "1h"); o.status != "ok" || o.reserve == nil || *o.reserve != 6000 {
		t.Errorf("B 1h = %+v", o)
	}
	if o := get("C", "1h"); o.status != "missing" {
		t.Errorf("C 1h = %+v", o)
	}
	if o := get("A", "6h"); o.status != "due" || o.pool != "PA2" {
		t.Errorf("A's later readings should move to the new pool: %+v", o)
	}
	var cur string
	_ = d.DB.QueryRow(ctx, `select current_pool from launches where base_mint = 'A'`).Scan(&cur)
	if cur != "PA2" || count(t, d, `select count(*) from launch_pools where role = 'graduated'`) != 1 {
		t.Errorf("graduation not recorded: current pool %s", cur)
	}

	// the as-of reader and the tables accept what live mode wrote
	data, err := model.Load(ctx, d.DB, *now)
	if err != nil {
		t.Fatal(err)
	}
	if r := publish.Compute(data, "live"); r == nil {
		t.Fatal("no result")
	}
}

func TestPauseAndCeilingStopCalls(t *testing.T) {
	d, f, _ := setup(t)
	ctx := context.Background()
	if _, err := d.DB.Exec(ctx, `update collect_state set paused = true`); err != nil {
		t.Fatal(err)
	}
	if err := d.Sample(ctx); !errors.Is(err, ErrPaused) {
		t.Errorf("paused sample err = %v", err)
	}
	if f.calls != 0 {
		t.Errorf("%d calls while paused", f.calls)
	}
	if _, err := d.DB.Exec(ctx, `update collect_state set paused = false`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.DB.Exec(ctx, `insert into api_calls (day, host, calls) values ((now() at time zone 'utc')::date, $1, $2)`,
		QuotaHost("sampler"), Ceiling("sampler")); err != nil {
		t.Fatal(err)
	}
	if err := d.Sample(ctx); !errors.Is(err, quota.ErrCeiling) {
		t.Errorf("over-ceiling sample err = %v", err)
	}
	if f.calls != 0 {
		t.Errorf("%d calls over the ceiling", f.calls)
	}
	ok, n, err := quota.Take(ctx, d.DB, "coingecko-test", 2)
	ok2, _, _ := quota.Take(ctx, d.DB, "coingecko-test", 2)
	ok3, n3, _ := quota.Take(ctx, d.DB, "coingecko-test", 2)
	if err != nil || !ok || n != 1 || !ok2 || ok3 || n3 != 2 {
		t.Errorf("take: %v %d %v %v %v %d", ok, n, err, ok2, ok3, n3)
	}
	if u := quota.Used(ctx, d.DB, "coingecko-test"); u != 2 {
		t.Errorf("used = %d", u)
	}
	// the app's own ceiling binds across loops (review finding 9)
	d.DailyCalls = 3
	if _, err := d.DB.Exec(ctx, `insert into api_calls (day, host, calls) values ((now() at time zone 'utc')::date, $1, 3)`, AppHost); err != nil {
		t.Fatal(err)
	}
	if err := d.Births(ctx); err != nil && !errors.Is(err, quota.ErrCeiling) {
		t.Fatal(err)
	}
	if err := d.MapLaunchpads(ctx); !errors.Is(err, quota.ErrCeiling) || f.calls != 0 {
		t.Errorf("over the app's ceiling: %v, %d calls", err, f.calls)
	}
}

func TestStatusWindow(t *testing.T) {
	due := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		age  string
		at   time.Duration
		want string
	}{{"1h", 5 * time.Minute, "ok"}, {"1h", 7 * time.Minute, "late"}, {"24h", 2 * time.Hour, "ok"}, {"7d", -16 * time.Hour, "ok"}, {"7d", 17 * time.Hour, "late"}} {
		if got := Status(c.age, due, due.Add(c.at)); got != c.want {
			t.Errorf("%s at %v: %s, want %s", c.age, c.at, got, c.want)
		}
	}
	if !InSubsample("x", 100) || InSubsample("x", 0) {
		t.Error("subsample bounds")
	}
	_ = fmt.Sprint()
}

// TestBagsAllowanceCacheAndNoStorage: My bags reads through the shared
// key at most ten times a wallet a day, answers repeats from memory and
// stores no balance or address.
func TestBagsAllowanceCacheAndNoStorage(t *testing.T) {
	d, f, now := setup(t)
	ctx := context.Background()
	b := &Bags{D: d, Salt: "test-salt"}
	h, _, err := b.Read(ctx, "WalletOne", "203.0.113.1")
	if err != nil || len(h) != 1 || h[0].Mint != "MINTA" || *h[0].ValueUSD != 12.5 {
		t.Fatalf("holdings = %+v, %v", h, err)
	}
	if _, _, err := b.Read(ctx, "WalletOne", "203.0.113.1"); err != nil || f.bags != 1 {
		t.Fatalf("a repeat within ten minutes called again: %d calls, %v", f.bags, err)
	}
	for i := 1; i < BagsPerWallet; i++ {
		*now = now.Add(BagsCache + time.Minute)
		if _, _, err := b.Read(ctx, "WalletOne", "203.0.113.1"); err != nil {
			t.Fatalf("read %d: %v", i+1, err)
		}
	}
	*now = now.Add(BagsCache + time.Minute)
	if _, _, err := b.Read(ctx, "WalletOne", "203.0.113.1"); !errors.Is(err, ErrAllowance) {
		t.Fatalf("the 11th read: %v", err)
	}
	if f.bags != BagsPerWallet {
		t.Errorf("%d calls for %d allowed", f.bags, BagsPerWallet)
	}
	if _, _, err := b.Read(ctx, "WalletTwo", "203.0.113.1"); err != nil {
		t.Errorf("another wallet was limited: %v", err)
	}
	// one address cycling wallets stops at its own allowance (review finding 12)
	for i := 0; i < BagsPerVisitor; i++ {
		*now = now.Add(BagsCache + time.Minute)
		_, _, err = b.Read(ctx, fmt.Sprintf("Fresh%d", i), "203.0.113.1")
	}
	if !errors.Is(err, ErrVisitorAllowance) {
		t.Errorf("after %d reads from one address: %v", BagsPerVisitor+BagsPerWallet+1, err)
	}
	if _, _, err := b.Read(ctx, "FreshOther", "198.51.100.7"); err != nil {
		t.Errorf("another visitor was limited: %v", err)
	}
	// a failed read spends no allowance
	f.mu.Lock()
	f.failBags = true
	f.mu.Unlock()
	before := count(t, d, `select coalesce(sum(calls), 0) from api_calls where host like 'bags:%'`)
	if _, _, err := b.Read(ctx, "FailWallet", "192.0.2.9"); err == nil {
		t.Error("the failed read answered")
	}
	if n := count(t, d, `select coalesce(sum(calls), 0) from api_calls where host like 'bags:%'`); n != before {
		t.Errorf("a failed read spent %d allowance", n-before)
	}
	if n := count(t, d, `select count(*) from api_calls where host like '%Wallet%'`); n != 0 {
		t.Error("a wallet address is stored in the allowance counter")
	}
	if n := count(t, d, `select count(*) from responses where url like '%Wallet%'`); n != 0 {
		t.Errorf("%d stored responses hold the wallet or its balances", n)
	}
}

// TestNoKeyStopsBeforeAnyCall: with the key file empty, a loop spends no
// allowance and makes no request; it runs once the key is filled.
func TestNoKeyStopsBeforeAnyCall(t *testing.T) {
	c := cg.New(nil, func() string { return "" })
	gated := 0
	c.Gate = func(context.Context, string) error { gated++; return nil }
	if _, _, err := c.For("sampler").Dexes(context.Background(), 1); !errors.Is(err, cg.ErrNoKey) || gated != 0 {
		t.Fatalf("err = %v, gate asked %d times", err, gated)
	}
	if !stopping(cg.ErrNoKey) {
		t.Error("a loop keeps going without a key")
	}
}

// TestBusySlotIsSampledAcrossIt: a slot holding far more pools than the
// cap is read at pages spread across it, not only at its end, and its
// sampled share is the pools taken over the slot's estimated pools.
func TestBusySlotIsSampledAcrossIt(t *testing.T) {
	d, f, _ := setup(t)
	ctx := context.Background()
	slot := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	f.pools = nil
	for i := 0; i < 600; i++ { // one every 3 seconds: 30 pages in the slot
		at := slot.Add(time.Duration(i) * 3 * time.Second)
		f.pools = append(f.pools, fakePool{fmt.Sprintf("P%04d", i), fmt.Sprintf("M%04d", i), "pump-fun", at, 9000, false, ""})
	}
	f.pages = nil
	sr, err := d.ReadSlot(ctx, Venues()[0], slot)
	if err != nil {
		t.Fatal(err)
	}
	if !sr.Spread || sr.ReadToEnd || sr.Pages > MaxPages {
		t.Fatalf("spread %v, read to end %v, pages %d", sr.Spread, sr.ReadToEnd, sr.Pages)
	}
	// every third of the slot holds some of the pools read
	parts := map[int]int{}
	for _, p := range sr.Pools {
		parts[int(p.CreatedAt.Sub(slot)/(10*time.Minute))]++
	}
	for i := 0; i < 3; i++ {
		if parts[i] == 0 {
			t.Errorf("no pools from minutes %d to %d of the slot (pages %v)", i*10, i*10+10, f.pages)
		}
	}
	if sr.Estimated < 540 || sr.Estimated > 660 {
		t.Errorf("estimated %d pools, 600 made (pages %v)", sr.Estimated, f.pages)
	}
	if err := d.sampleSlot(ctx, Venues()[0], slot); err != nil {
		t.Fatal(err)
	}
	var share float64
	_ = d.DB.QueryRow(ctx, `select pools_taken::float8 / pools_estimated from sample_slots where launchpad_id = 'pump-fun' and slot_start = $1`, slot).Scan(&share)
	if share < 0.07 || share > 0.1 {
		t.Errorf("sampled share %.3f, about 50 of 600", share)
	}
}

func TestPageAt(t *testing.T) {
	end := time.Date(2026, 12, 1, 10, 30, 0, 0, time.UTC)
	// page n ends n minutes before the slot's end
	ms := []mark{{0, end}, {1, end.Add(-time.Minute)}, {10, end.Add(-10 * time.Minute)}}
	for _, c := range []struct {
		t    time.Time
		want float64
	}{{end.Add(-30 * time.Second), 0.5}, {end.Add(-5 * time.Minute), 5}, {end.Add(-20 * time.Minute), 20}} {
		if got := pageAt(c.t, append([]mark(nil), ms...)); math.Abs(got-c.want) > 0.01 {
			t.Errorf("pageAt(%s) = %.2f, want %.2f", c.t.Format("15:04:05"), got, c.want)
		}
	}
}

// TestOneHourReadingsOnTime walks the clock in one-minute ticks with the
// live cadence (sampler every 5 minutes, reader every 2) over launches born
// one a minute, and counts how many 1-hour readings are inside their
// window (review finding 2).
func TestOneHourReadingsOnTime(t *testing.T) {
	d, f, now := setup(t)
	ctx := context.Background()
	start := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	f.pools = nil
	for i := 0; i < 240; i++ {
		f.pools = append(f.pools, fakePool{fmt.Sprintf("Q%04d", i), fmt.Sprintf("N%04d", i), "pump-fun", start.Add(time.Duration(i) * time.Minute), 9000, false, ""})
	}
	for m := 0; m <= 4*60; m++ {
		*now = start.Add(time.Duration(m) * time.Minute)
		if m%5 == 0 {
			if err := d.Sample(ctx); err != nil {
				t.Fatalf("sample at %s: %v", now.Format("15:04"), err)
			}
		}
		if m%2 == 0 {
			if err := d.Read(ctx); err != nil {
				t.Fatalf("read at %s: %v", now.Format("15:04"), err)
			}
		}
	}
	// launches born 10:00 to 12:30 have had their 1-hour reading
	var ok, other int
	_ = d.DB.QueryRow(ctx, `select count(*) filter (where o.status = 'ok'), count(*) filter (where o.status <> 'ok')
		from observations o join launches l on l.id = o.launch_id where o.age = '1h' and l.born_at < '2026-12-01 12:30Z'`).Scan(&ok, &other)
	if ok == 0 || float64(ok)/float64(ok+other) < 0.98 {
		t.Errorf("1-hour readings on time: %d of %d", ok, ok+other)
	}
}

func TestVenueAssignBySuffixThenCategory(t *testing.T) {
	v := Venue{Dex: "shared", Pads: []Pad{
		{ID: "a", MintSuffix: "bonk"},
		{ID: "b", Cats: []string{"cat-b"}},
		{ID: "rest"},
	}}
	for _, c := range []struct {
		mint string
		cats []string
		want string
	}{{"XYZbonk", nil, "a"}, {"XYZ", []string{"cat-b"}, "b"}, {"XYZ", nil, "rest"}} {
		if got := v.Assign(c.mint, c.cats); got != c.want {
			t.Errorf("Assign(%s, %v) = %s, want %s", c.mint, c.cats, got, c.want)
		}
	}
	if v.BySuffix() {
		t.Error("a pad told apart by category needs token info")
	}
}

// TestNoAnswerIsNotDeath: an answer with none of the pools asked is a
// failed read, and a graduation whose new pool CoinGecko has not indexed
// keeps the old pool's reading (review finding 3).
func TestNoAnswerIsNotDeath(t *testing.T) {
	d, f, now := setup(t)
	ctx := context.Background()
	if err := d.Sample(ctx); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	for i := range f.pools {
		f.pools[i].reserve = -1 // none returned
	}
	f.mu.Unlock()
	*now = time.Date(2026, 12, 1, 11, 52, 0, 0, time.UTC) // all six 1-hour readings are open
	if err := d.Read(ctx); err == nil {
		t.Error("an empty answer was taken as an answer")
	}
	if n := count(t, d, `select count(*) from observations where status = 'missing' or missed_at is not null`); n != 0 {
		t.Fatalf("%d readings marked missing from an empty answer", n)
	}
	// A graduates to a pool CoinGecko does not return yet
	f.mu.Lock()
	for i := range f.pools {
		f.pools[i].reserve = 9000
	}
	f.pools[0].completed, f.pools[0].migrated = true, "PA9"
	f.mu.Unlock()
	if err := d.Read(ctx); err != nil {
		t.Fatal(err)
	}
	var st string
	var res *float64
	_ = d.DB.QueryRow(ctx, `select o.status, o.reserve_usd::float8 from observations o join launches l on l.id = o.launch_id
		where l.base_mint = 'A' and o.age = '1h'`).Scan(&st, &res)
	if st == "missing" || st == "due" || res == nil {
		t.Errorf("A at graduation = %s %v, want the old pool's reading", st, res)
	}
}

// TestRevisitAtSevenDays covers review finding 7: a launch alive at its
// 7-day reading has its token info read again, and the listing and sectors
// found then count only from that time on; a launch dead at 7 days is not
// read again.
func TestRevisitAtSevenDays(t *testing.T) {
	d, f, now := setup(t)
	ctx := context.Background()
	if err := d.MapLaunchpads(ctx); err != nil {
		t.Fatal(err)
	}
	if err := d.Sample(ctx); err != nil {
		t.Fatal(err)
	}
	if n := count(t, d, `select count(*) from launches where coingecko_coin_id is not null`); n != 0 {
		t.Fatalf("%d launches listed at birth", n)
	}
	*now = now.AddDate(0, 0, 8)
	if _, err := d.DB.Exec(ctx, `update observations o set status = 'ok', observed_at = $1,
		reserve_usd = case when l.base_mint = 'A' then 9000 else 10 end, swaps_24h = 0
		from launches l where l.id = o.launch_id and o.age = '7d'`, *now); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.listed = map[string]string{"A": "token-a", "B": "token-b"}
	f.cats["A"] = []string{"solana-meme-coins"}
	f.mu.Unlock()
	if err := d.Revisits(ctx); err != nil {
		t.Fatal(err)
	}
	if n := count(t, d, `select count(*) from launches where revisit_read_at is not null`); n != 1 {
		t.Errorf("%d launches revisited, want only A (alive at 7 days)", n)
	}
	if n := count(t, d, `select count(*) from launches where base_mint = 'A' and coingecko_coin_id = 'token-a' and listed_at = $1`, *now); n != 1 {
		t.Error("A's listing was not stored with the time it was read")
	}
	if n := count(t, d, `select count(*) from launch_sectors s join launches l on l.id = s.launch_id where l.base_mint = 'A' and s.read_at = $1`, *now); n != 1 {
		t.Error("A's sector was not stored with the time it was read")
	}
	calls := f.calls
	if err := d.Revisits(ctx); err != nil || f.calls != calls {
		t.Errorf("a second pass read again: %d calls, %v", f.calls-calls, err)
	}
	// read as of the day before, A was not listed; its sector from the
	// 7-day read is never used for the survival split (survivors only)
	for _, c := range []struct {
		at   time.Time
		want bool
	}{{now.Add(-24 * time.Hour), false}, {*now, true}} {
		m, err := model.Load(ctx, d.DB, c.at)
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range m.Launches {
			var mint string
			_ = d.DB.QueryRow(ctx, `select base_mint from launches where id = $1`, l.ID).Scan(&mint)
			if mint == "A" && (l.Listed != c.want || len(m.Sectors[l.ID]) > 0) {
				t.Errorf("as of %v: A listed %v, sectors %v; want listed %v and no sector", c.at, l.Listed, m.Sectors[l.ID], c.want)
			}
		}
	}
}

// TestEventsReadAfterDeaths covers review finding 10: events are read for
// covered pools with a reading under the highest floor since their last
// read, each read is logged, and a pool is not read again until it has a
// new such reading.
func TestEventsReadAfterDeaths(t *testing.T) {
	if Ceiling(deathsLoop) == 0 {
		t.Skip("the deaths loop is parked (audit 5 Dec): Events is not scheduled and has no calls")
	}
	d, f, now := setup(t)
	ctx := context.Background()
	if err := d.MapLaunchpads(ctx); err != nil {
		t.Fatal(err)
	}
	if err := d.Sample(ctx); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := d.DB.QueryRow(ctx, `select id from launches where base_mint = 'A'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	// A graduated to a PumpSwap pool, read at 1 hour above every floor, then under one at 6 hours
	if _, err := d.DB.Exec(ctx, `insert into launch_pools (launch_id, pool_address, dex_id, role, created_at) values ($1, 'PA2', 'pumpswap', 'graduated', $2)`, id, *now); err != nil {
		t.Fatal(err)
	}
	set := func(age string, reserve float64, at time.Time) {
		if _, err := d.DB.Exec(ctx, `update observations set status = 'ok', pool_address = 'PA2', reserve_usd = $3, observed_at = $4 where launch_id = $1 and age = $2`,
			id, age, reserve, at); err != nil {
			t.Fatal(err)
		}
	}
	set("1h", 90000, now.Add(time.Minute))
	if err := d.Events(ctx); err != nil || len(f.events) != 0 {
		t.Fatalf("a pool above every floor was read: %v %v", f.events, err)
	}
	set("6h", 800, now.Add(5*time.Hour))
	*now = now.Add(5*time.Hour + 10*time.Minute)
	if err := d.Events(ctx); err != nil || len(f.events) != 1 || f.events[0] != "PA2" {
		t.Fatalf("events read for %v (%v), want PA2 once", f.events, err)
	}
	if n := count(t, d, `select count(*) from event_reads where pool_address = 'PA2' and read_at = $1`, *now); n != 1 {
		t.Error("the read was not logged")
	}
	if err := d.Events(ctx); err != nil || len(f.events) != 1 {
		t.Errorf("read again with no new reading: %v", f.events)
	}
}

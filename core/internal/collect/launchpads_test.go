package collect

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mide-clp/longtail-platform/go/wallet"
)

func TestLaunchRule(t *testing.T) {
	for id, want := range map[string]bool{"heaven": true, "orca": false, "newpad-fun": true, "some-launchpad": true, "plain-amm": false} {
		if got, _ := LaunchRule(id, id); got != want {
			t.Errorf("%s: %v", id, got)
		}
	}
}

func TestKeyPad(t *testing.T) {
	whole := Venue{Dex: "meteora-dbc", Pads: []Pad{{ID: "meteora-dbc"}}}
	split := Venue{Dex: "raydium-launchlab", Pads: []Pad{{ID: "raydium-launchlab", Keys: []string{"R"}}, {ID: "raydium-launchlab-trix", Keys: []string{"T"}}, {ID: "raydium-launchlab-other", Other: true}}}
	for _, c := range []struct {
		v     Venue
		key   string
		known bool
		want  string
	}{
		{whole, "X", true, "meteora-dbc"}, {whole, "", false, "meteora-dbc"},
		{split, "T", true, "raydium-launchlab-trix"}, {split, "R", true, "raydium-launchlab"},
		{split, "X", true, "raydium-launchlab-other"}, {split, "", false, ""},
	} {
		if got := c.v.KeyPad(c.key, c.known); got != c.want {
			t.Errorf("%s %q: %q, want %q", c.v.Dex, c.key, got, c.want)
		}
	}
}

// fakeChain answers getMultipleAccounts from a table of accounts.
func fakeChain(t *testing.T, accs map[string][]byte, owner map[string]string) (func() *wallet.Client, *int) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var req struct {
			ID     any   `json:"id"`
			Params []any `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		var vals []any
		for _, a := range req.Params[0].([]any) {
			b, ok := accs[a.(string)]
			if !ok {
				vals = append(vals, nil)
				continue
			}
			vals = append(vals, map[string]any{"owner": owner[a.(string)], "data": []string{base64.StdEncoding.EncodeToString(b), "base64"}})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": map[string]any{"value": vals}})
	}))
	t.Cleanup(srv.Close)
	c := wallet.NewClient(srv.URL, srv.Client())
	return func() *wallet.Client { return c }, &calls
}

func key32(b byte) []byte { k := make([]byte, 32); k[0], k[31] = b, 7; return k }

// TestLaunchLabSplit: pools are filed by the platform account they name; a
// platform with a plain name, a web address and 20 pools is named, a key
// with fewer pools goes to Other, and so does a pool whose account is gone.
func TestLaunchLabSplit(t *testing.T) {
	d, _, _ := setup(t)
	ctx := context.Background()
	prog := Keyed["raydium-launchlab"].Program
	accs, owner := map[string][]byte{}, map[string]string{}
	trix, unknown := key32(1), key32(2)
	slot := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	add := func(i int, k []byte) {
		mint := key32(byte(100 + i))
		pool := make([]byte, 429)
		copy(pool[173:], k)
		copy(pool[205:], mint)
		addr := fmt.Sprintf("pool%02d", i)
		if k != nil {
			accs[addr], owner[addr] = pool, prog
		}
		if _, err := d.DB.Exec(ctx, `insert into launches (base_mint, launchpad_id, first_pool, current_pool, born_at, slot_start)
			values ($1, 'raydium-launchlab', $2, $2, $3, $3)`, wallet.Base58Encode(mint), addr, slot); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 22; i++ {
		add(i, trix)
	}
	for i := 22; i < 27; i++ {
		add(i, unknown)
	}
	add(27, nil)
	plat := make([]byte, 944)
	copy(plat[112:], "TRiX")
	copy(plat[176:], "https://trix.market")
	accs[wallet.Base58Encode(trix)], owner[wallet.Base58Encode(trix)] = plat, prog
	if _, err := d.DB.Exec(ctx, `insert into read_slots (launchpad_id, slot_start, source, pages_read, pools_taken, read_to_end, read_at, pools_estimated, slot_minutes)
		values ('raydium-launchlab', $1, 'megafilter', 1, 28, true, $1, 56, 30)`, slot); err != nil {
		t.Fatal(err)
	}
	var calls *int
	d.Chain, calls = fakeChain(t, accs, owner)
	if err := d.NameKeys(ctx); err != nil {
		t.Fatal(err)
	}
	for pad, want := range map[string]int{"raydium-launchlab-trix": 22, "raydium-launchlab-other": 6, "raydium-launchlab": 0} {
		if n := count(t, d, `select count(*) from launches where launchpad_id = $1`, pad); n != want {
			t.Errorf("%s: %d launches, want %d", pad, n, want)
		}
	}
	if n := count(t, d, `select coalesce(sum(pools_estimated), 0) from read_slots where slot_start = $1`, slot); n < 55 || n > 57 {
		t.Errorf("estimates after the split add to %d, want 56", n)
	}
	if n := count(t, d, `select pools_taken from read_slots where slot_start = $1 and launchpad_id = 'raydium-launchlab-trix'`, slot); n != 22 {
		t.Errorf("the slot says TRiX took %d, want its 22 launches", n)
	}
	if n := count(t, d, `select count(*) from read_slots where slot_start = $1 and slot_minutes = 30`, slot); n != 3 {
		t.Errorf("%d pads have the slot, want 3", n)
	}
	// the list in use now tells the venue apart; a second run reads nothing again
	before := *calls
	if err := d.NameKeys(ctx); err != nil {
		t.Fatal(err)
	}
	if *calls != before {
		t.Errorf("a second run made %d reads", *calls-before)
	}
	for _, v := range Venues() {
		if v.Dex == "raydium-launchlab" && len(v.Pads) != 3 {
			t.Errorf("LaunchLab has %d launchpads in use", len(v.Pads))
		}
	}
	current.Store(nil)
}

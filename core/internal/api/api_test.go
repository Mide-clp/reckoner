package api_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/half-life/core/internal/api"
	"github.com/mide-clp/half-life/core/internal/collect"
	"github.com/mide-clp/half-life/core/internal/daybook"
	"github.com/mide-clp/half-life/core/internal/dayedition"
	"github.com/mide-clp/half-life/core/internal/model"
	"github.com/mide-clp/half-life/core/internal/publish"
	"github.com/mide-clp/half-life/core/internal/testdb"
	"github.com/mide-clp/half-life/core/internal/testdb/synthset"
)

const fakeKey = "CG-fakekey-must-never-appear-0001"
const fakeToken = "admin-token-must-never-appear-0002"

// noNetwork fails any request the process makes through the default
// transport and counts it.
type noNetwork struct{ n atomic.Int64 }

func (t *noNetwork) RoundTrip(r *http.Request) (*http.Response, error) {
	t.n.Add(1)
	return nil, errors.New("the read API must not call out: " + r.URL.Host)
}

func TestServesEveryRouteWithoutSecretsOrCalls(t *testing.T) {
	block := &noNetwork{}
	old := http.DefaultTransport
	http.DefaultTransport = block
	t.Cleanup(func() { http.DefaultTransport = old })

	db := testdb.Open(t)
	ctx := context.Background()
	set, err := synthset.Find()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := synthset.Ensure(ctx, db, set); err != nil {
		t.Fatal(err)
	}
	asOf := set.Manifest.AsOf
	d, err := model.Load(ctx, db, asOf)
	if err != nil {
		t.Fatal(err)
	}
	mc, err := model.LoadContext(ctx, db, asOf)
	if err != nil {
		t.Fatal(err)
	}
	r := publish.Compute(d, set.Manifest.Kind)
	if err := publish.Save(ctx, db, r); err != nil {
		t.Fatal(err)
	}
	// one day's edition, made as the nightly job makes it
	dir := t.TempDir()
	edDay := asOf.UTC().Truncate(24*time.Hour).AddDate(0, 0, -2)
	oneDay := daybook.Kind{Name: dayedition.Name, Ext: "json", Lines: dayedition.Lines,
		Days: func(context.Context, *pgxpool.Pool, time.Time) ([]time.Time, error) { return []time.Time{edDay}, nil }}
	made, err := daybook.Make(ctx, db, dir, asOf, oneDay)
	if err != nil || len(made) != 1 {
		t.Fatalf("edition: %v %v", made, err)
	}
	ed := "/api/editions/" + edDay.Format("2006-01-02")

	// Put the fake key in a stored answer's URL and in a loop's last error.
	// Then a leak makes the test fail.
	if _, err := db.Exec(ctx, `insert into responses (hash, url, fetched_at, bytes) values ('leak', $1, now(), 1)`,
		"https://pro-api.coingecko.com/api/v3/x?x_cg_pro_api_key="+fakeKey); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `insert into loop_runs (name, last_started, last_finished, last_ok, last_error) values ('reader', now(), now(), false, $1)
		on conflict (name) do update set last_error = excluded.last_error`, "401 for key "+fakeKey); err != nil {
		t.Fatal(err)
	}
	srv := api.New(db, api.Settings{RecordsDir: dir,
		AdminToken: fakeToken, Cluster: "mainnet-beta", Secrets: []string{fakeKey, fakeToken}}, api.Hooks{
		Ops: func(ctx context.Context, admin bool) (any, error) {
			states, _, err := collect.States(ctx, db, nil)
			if !admin {
				states = collect.ForReaders(states)
			}
			return map[string]any{"loops": states}, err
		},
	})
	srv.SetResult(r, mc)
	hs := httptest.NewServer(srv.Handler())
	defer hs.Close()
	client := &http.Client{Transport: &http.Transport{}} // the test's own calls to the test server only

	get := func(path string) (int, string) {
		resp, err := client.Get(hs.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}

	var meta struct {
		Cohort struct{ From string } `json:"cohort"`
	}
	_, body := get("/api/meta")
	_ = json.Unmarshal([]byte(body), &meta)
	pad := d.Pads[0].ID
	var fig string
	for id := range r.Figures {
		fig = id
		break
	}
	routes := []string{"/healthz", "/api/meta", "/api/life-tables", "/api/lists/card", "/api/lists/trending_pools", "/api/narratives/named", "/api/narratives/solana",
		"/api/editions", ed, ed + "/memo", "/api/launchpads", "/api/launchpads/" + pad}
	// routes that no page reads do not answer 200
	for _, p := range []string{"/api/editions/1", "/api/launchpads/no-such-launchpad", "/api/figures/" + fig, "/api/buyers", "/api/mood", "/api/deaths"} {
		if code, _ := get(p); code == 200 {
			t.Errorf("%s still answers", p)
		}
	}
	for _, p := range []string{"/api/pipeline", "/api/ops"} {
		if code, _ := get(p); code != 404 {
			t.Errorf("%s for someone who is not an admin: %d, want 404", p, code)
		}
	}
	for _, p := range routes {
		code, body := get(p)
		if code != 200 {
			t.Errorf("%s: %d %.200s", p, code, body)
		}
		if strings.Contains(body, fakeKey) || strings.Contains(body, fakeToken) {
			t.Errorf("%s leaks a secret", p)
		}
	}
	// The launchpad table's Since last week: the week before the cohort has its
	// own tables at the same floor. A week with no tables is a 404. It never gets
	// the latest week's tables under another name.
	var lt struct {
		Cohort struct{ From string } `json:"cohort"`
		Weeks  []struct {
			From    string
			Partial bool
		} `json:"weeks"`
		All struct {
			N    int `json:"n"`
			Rows []struct {
				Age    string `json:"age"`
				NotYet int    `json:"not_yet"`
			} `json:"rows"`
		} `json:"all"`
		Floor float64 `json:"floor"`
	}
	_, body = get("/api/life-tables")
	_ = json.Unmarshal([]byte(body), &lt)
	cur := lt.Cohort.From
	if len(lt.Weeks) < 2 {
		t.Fatalf("weeks %v: want at least two to compare", lt.Weeks)
	}
	// the week before the cohort. A partial week (in progress) can follow the
	// cohort in the list. It is never the cohort.
	prev := ""
	for i, w := range lt.Weeks {
		if w.From == cur && i > 0 {
			prev = lt.Weeks[i-1].From
		}
		if w.Partial && w.From <= cur {
			t.Errorf("week %s is partial but not after the cohort %s", w.From, cur)
		}
	}
	code, body := get("/api/life-tables?floor=1000&cohort=" + prev)
	lt.Cohort.From, lt.All.N = "", 0
	_ = json.Unmarshal([]byte(body), &lt)
	if code != 200 || lt.Cohort.From != prev || lt.Cohort.From == cur || lt.All.N == 0 || lt.Floor != 1000 || len(lt.All.Rows) == 0 {
		t.Errorf("previous week %s: %d, cohort %s, n %d, floor %v", prev, code, lt.Cohort.From, lt.All.N, lt.Floor)
	}
	if code, _ := get("/api/life-tables?cohort=2001-01-01"); code != 404 {
		t.Errorf("a week with no launches: %d, want 404", code)
	}

	agree(t, get)

	// every admin route is a 404 to anyone else
	for _, p := range []string{"/api/editions", "/api/collect/pause", "/api/collect/resume"} {
		resp, err := client.Post(hs.URL+p, "application/json", nil)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("POST %s for someone who is not an admin: %d, want 404", p, resp.StatusCode)
		}
	}
	if n := block.n.Load(); n != 0 {
		t.Errorf("the read API made %d outbound requests", n)
	}

	// the edition's file is served exactly as fingerprinted, and building
	// the day again gives the same fingerprint
	_, file := get(ed + "/files/" + "edition-" + edDay.Format("2006-01-02") + ".json")
	sum := sha256.Sum256([]byte(file))
	if hex.EncodeToString(sum[:]) != made[0].SHA256 {
		t.Error("the served edition does not match its fingerprint")
	}
	again, _, err := dayedition.Lines(ctx, db, edDay)
	sum = sha256.Sum256(again)
	if err != nil || hex.EncodeToString(sum[:]) != made[0].SHA256 {
		t.Errorf("the day's edition changed between two builds (%v)", err)
	}
}

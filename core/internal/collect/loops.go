// Package collect names Half-Life's background loops, their schedules and
// their daily CoinGecko call ceilings, and reports their state.
package collect

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Loop is one background loop.
type Loop struct {
	Name     string `json:"name"`
	Label    string `json:"label"`
	Schedule string `json:"schedule"`
	Ceiling  int    `json:"ceiling"`           // CoinGecko calls a day; 0 for none
	Feature  string `json:"feature,omitempty"` // what the loop serves: shown to the operator only
}

// Loops are every loop, in the order the collection page lists them.
var Loops = []Loop{
	{"launchpads.map", "Launchpad map", "Daily, 00:05 UTC", 40, "Launchpad map"},
	{"discovery", "Every new token on every launchpad", "Every 5 minutes, half-hour slots", 3600, "Discovery (about 2,600 pages a day)"},
	{"reader", "Checks as a token ages", "Every 2 minutes", 5500, "Readings as a pool ages (about 4,000 a day once a week of launches is held)"},
	{"backfill", "Older weeks", "Off: CoinGecko no longer lists a fifth of the dead pools from days ago, so a backfill would overstate survival (checked 5 Dec 2026)", 0, "Older weeks on day one"},
	{"chain", "Safety checks, largest holders and creator of every new token, from Solana", "Every 2 minutes", 0, "Holders and safety; repeat creators (no CoinGecko calls)"},
	{"birth", "Holder counts for tokens with $5,000 or more in their pool at 1 hour; token info again at 7 days for tokens still trading", "Every 10 minutes", 1800, "Holders (about 1,500 tokens a day)"},
	{"narratives", "Themes", "Daily, 00:20 UTC", 10, "Narratives"},
	{"mood", "Market mood", "Daily, 00:25 UTC", 5, "Market mood"},
	{"buyers", "Early buys", "Parked", 0, "Who buys the survivors (parked)"},
	{"deaths", "Liquidity events", "Parked", 0, "Cause of death (parked: no page shows it)"},
	{"lists", "CoinGecko's trending and new lists", "Every 15 minutes; top gainers and losers hourly", 1400, "List recorder (9 calls a run, 10 on the hour; about 890 a day)"},
	{"lists.coins", "Which coins are on Solana", "Daily, 00:03 UTC", 3, "trending coins and top gainers and losers are counted for Solana ones only (1 call)"},
	{"panel", "Every Solana pool with $10,000 or more", "Once a day from 00:45 UTC, read over a few runs every 30 minutes", 1000, "Daily panel (about 400 pages at $25,000; more at $10,000)"},
	{"followups", "What happened after a token was listed", "Every 5 minutes: 1, 6 and 24 hours after its first appearance that day", 400, "Follow-up readings"},
	{"narratives.prices", "Prices of named narratives' coins", "Daily, 00:35 UTC", 20, "every coin frozen in a named narrative, 250 a call, so its result uses its own coins"},
	{"narratives.detect", "Narrative detector", "Every 30 minutes until the day's run is done, once the day's members and histories are in (20:00 UTC at the latest)", 0, "detector and conditions: calls frozen with members and conditions; the day's record goes to Solana that night"},
	{"controls", "Random tokens, for comparison", "Every 15 minutes: one similar pool from the daily panel for each pool listed in the last hour", 200, "Comparison draws (pools/multi, 50 a call)"},
	{"categories", "Categories and the whole market", "Daily, 00:10 UTC", 160, "Narratives inputs: category totals, /global, onchain categories and the pools of the 50 busiest. A second page is read when the first holds under 20 Solana pools (about 100 calls)"},
	{"narratives.members", "Who is in each narrative today", "Every 30 minutes until the day's members are read", 200, "Narratives: 60 screened categories, 25 largest members each, frozen daily, and 11 groups of coins no narrative counts (about 72 calls; about 140 on a day the screen is picked)"},
	{"narratives.history", "Coin histories for the baselines", "Every 5 minutes, 150 coins a run, each coin once", 1200, "Narratives: /coins/{id}/market_chart?days=max once per member, Bitcoin and the whole market"},
	{"sol.price", "SOL price", "Daily, 00:15 UTC", 2, "Life tables"},
	{"tables", "Life tables", "Every 30 minutes", 0, "Life tables"},
	{"edition", "Daily edition", "Daily, 00:20 UTC", 0, "Editions: the day's file and its memo"},
	{"usage", "Usage reading", "Every 15 minutes", 100, "CoinGecko connection and call meter"},
	{"bags", "My bags", "When a signed-in reader asks", 2000, "My bags (10 reads a wallet a day)"},
	{"wallet", "Wallet look-ups", "When a reader pastes a wallet", 500, "a pasted wallet's last 100 trades for the lists, and its balances for the narratives. Each is read 10 times a wallet a day at most"},
	{"follows", "Buys of wallets readers follow", "Every 30 minutes, each wallet every 6 hours", 1000, "The latest trades of each wallet a reader follows: what it bought, and whether the token was on a list"},
	{"retention", "Retention", "Daily, 00:40 UTC", 0, "Buys of wallets readers follow, older than 45 days, are deleted"},
}

// Ceiling is a loop's daily ceiling.
func Ceiling(name string) int {
	for _, l := range Loops {
		if l.Name == name {
			return l.Ceiling
		}
	}
	return 0
}

// AppHost is the api_calls host every CoinGecko call is also counted under,
// for the app's own daily ceiling. It is no loop's, so totals never count
// it twice.
const AppHost = "coingecko-app"

// QuotaHost is the api_calls host a loop's CoinGecko calls are counted under.
func QuotaHost(loop string) string { return "coingecko-" + loop }

// TotalCeiling is the sum of the loops' daily ceilings; the app's own
// ceiling (HALFLIFE_DAILY_CALLS) is lower and binds first.
func TotalCeiling() int {
	n := 0
	for _, l := range Loops {
		n += l.Ceiling
	}
	return n
}

// State is one loop as the collection page shows it.
type State struct {
	Loop
	Running      bool       `json:"running"`
	State        string     `json:"state"`
	LastStarted  *time.Time `json:"last_started"`
	LastFinished *time.Time `json:"last_finished"`
	LastOK       *bool      `json:"last_ok"`
	LastError    *string    `json:"last_error"`
	CallsToday   int        `json:"calls_today"`
}

// States reads every loop's last run and today's calls. running says which
// loops this process started.
func States(ctx context.Context, db *pgxpool.Pool, running map[string]bool) ([]State, int, error) {
	type row struct {
		started, finished *time.Time
		ok                *bool
		err               *string
	}
	runs := map[string]row{}
	rows, err := db.Query(ctx, `select name, last_started, last_finished, last_ok, last_error from loop_runs`)
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var n string
		var x row
		if rows.Scan(&n, &x.started, &x.finished, &x.ok, &x.err) == nil {
			runs[n] = x
		}
	}
	rows.Close()
	calls := map[string]int{}
	rows, err = db.Query(ctx, `select host, calls from api_calls where day = (now() at time zone 'utc')::date`)
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var h string
		var n int
		if rows.Scan(&h, &n) == nil {
			calls[h] = n
		}
	}
	rows.Close()
	var out []State
	total := 0
	for _, l := range Loops {
		x := runs[l.Name]
		st := State{Loop: l, Running: running[l.Name], LastStarted: x.started, LastFinished: x.finished, LastOK: x.ok, LastError: x.err,
			CallsToday: calls[QuotaHost(l.Name)]}
		total += st.CallsToday
		switch {
		case !st.Running:
			st.State = "off"
		case x.ok != nil && !*x.ok:
			st.State = "failed last time"
		case x.finished != nil:
			st.State = "running"
		default:
			st.State = "starting"
		}
		out = append(out, st)
	}
	return out, total, nil
}

// ForReaders strips what only the operator sees from loop states: error
// text (it can carry a provider's message) and what each loop serves.
func ForReaders(states []State) []State {
	out := make([]State, len(states))
	for i, st := range states {
		st.Feature, st.LastError = "", nil
		out[i] = st
	}
	return out
}

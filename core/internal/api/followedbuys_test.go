package api

import (
	"context"
	"testing"
	"time"

	"github.com/mide-clp/half-life/core/internal/account"
	"github.com/mide-clp/half-life/core/internal/testdb"
)

// A followed wallet bought MA (on Trending that day, twice), MB (a coin on
// Biggest gainers through its Solana mint) and MC (on no list) on 5 Dec, and
// MA again on 6 Dec (on no list that day). The edition of 5 Dec names the
// two on a list; 6 Dec is not marked; unfollowing drops the kept buys.
func TestFollowedBuys(t *testing.T) {
	db := testdb.Open(t)
	ctx := context.Background()
	exec := func(q string, a ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, q, a...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`insert into coin_platforms (day, coin_id, solana_mint) values ('2026-12-05', 'coin-b', 'MB')`)
	exec(`insert into list_appearances (id, list, side, day, kind, member, base_mint, first_seen_at, first_rank, price_usd, reserve_usd) values
		(1, 'trending_pools', '', '2026-12-05', 'pool', 'PA', 'MA', '2026-12-05 10:00Z', 3, 1, 50000),
		(3, 'top_gainers_losers', 'gainers', '2026-12-05', 'coin', 'coin-b', null, '2026-12-05 10:30Z', 4, 2, null)`)
	exec(`insert into list_snapshots (id, list, params, fetched_at, status) values (1, 'trending_pools', '', '2026-12-05 10:00Z', 200)`)
	exec(`insert into list_members (snapshot_id, list, side, rank, fetched_at, kind, member, name) values (1, 'trending_pools', '', 3, '2026-12-05 10:00Z', 'pool', 'PA', 'Alpha')`)
	exec(`insert into following (wallet, kind, target, created_at) values ('reader', 'wallet', 'W1111111111111111111111111111111', now())`)
	exec(`insert into followed_buys (wallet, mint, pool, at, read_at) values
		('W1111111111111111111111111111111', 'MA', 'PA', '2026-12-05 11:00Z', now()),
		('W1111111111111111111111111111111', 'MA', 'PA', '2026-12-05 13:00Z', now()),
		('W1111111111111111111111111111111', 'MB', 'PB', '2026-12-05 12:00Z', now()),
		('W1111111111111111111111111111111', 'MC', 'PC', '2026-12-05 14:00Z', now()),
		('W1111111111111111111111111111111', 'MA', 'PA', '2026-12-06 09:30Z', now())`)
	s := &Server{DB: db}
	d5 := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	bs, err := s.followedBuys(ctx, "W1111111111111111111111111111111", d5, d5.AddDate(0, 0, 1))
	if err != nil || len(bs) != 4 {
		t.Fatalf("%d buys, %v", len(bs), err)
	}
	say, listed := buysSay(bs, "that day")
	if want := "It bought 3 tokens that day. 2 were on a list the day they were bought: Alpha (Trending on Solana), a token (Biggest gainers)."; say != want || listed != 2 {
		t.Errorf("%q\nwant %q", say, want)
	}
	bs, _ = s.followedBuys(ctx, "W1111111111111111111111111111111", d5.AddDate(0, 0, 1), d5.AddDate(0, 0, 2))
	if say, listed := buysSay(bs, "that day"); listed != 0 || say != "It bought one token that day. None was on a list the day it was bought." {
		t.Errorf("6 Dec: %q", say)
	}
	exec(`delete from following`)
	if err := account.DropUnfollowed(ctx, db); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = db.QueryRow(ctx, `select count(*) from followed_buys`).Scan(&n)
	if n != 0 {
		t.Errorf("%d buys kept for a wallet nobody follows", n)
	}
}

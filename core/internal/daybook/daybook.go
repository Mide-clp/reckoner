// Package daybook is the daily record (PLAN-v3, A5): once a UTC day is
// over, every list membership recorded that day is written to a file in a
// fixed order, its SHA-256 is kept, and the hash goes to Solana as a memo,
// one memo a day. Anyone holding the file can hash it and compare.
package daybook

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/half-life/core/internal/app"
	"github.com/mide-clp/half-life/core/internal/proof"
)

// Lists is the record of CoinGecko's lists as recorded.
const Lists = "lists"

// ErrInFlight is returned while a memo sent earlier may still land.
var ErrInFlight = errors.New("a memo sent earlier may still land; it is checked again on the next pass")

// Day is one day's record.
type Day struct {
	Day    time.Time
	SHA256 string
	Items  int
	Status string
}

// Memo is the text sent for kind's record of day.
func Memo(kind string, day time.Time, sha string) string {
	return fmt.Sprintf("%s:v1:%s:%s:%s", app.Slug, kind, day.UTC().Format("2006-01-02"), sha)
}

// Lines is the record of one day's list memberships: a header line, then
// one line per member as read, ordered by time read, list, side, rank and
// member. Tabs separate the fields: time read (UTC, seconds), list, side
// (empty except for top gainers and losers), rank, member (pool address or
// CoinGecko coin id).
func Lines(ctx context.Context, db *pgxpool.Pool, day time.Time) ([]byte, int, error) {
	from := day.UTC().Truncate(24 * time.Hour)
	rows, err := db.Query(ctx, `select fetched_at, list, side, rank, member from list_members
		where fetched_at >= $1 and fetched_at < $2 order by fetched_at, list, side, rank, member`, from, from.Add(24*time.Hour))
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var b bytes.Buffer
	fmt.Fprintf(&b, "%s lists v1 %s\n", app.Slug, from.Format("2006-01-02"))
	n := 0
	for rows.Next() {
		var at time.Time
		var list, side, member string
		var rank int
		if err := rows.Scan(&at, &list, &side, &rank, &member); err != nil {
			return nil, 0, err
		}
		fmt.Fprintf(&b, "%s\t%s\t%s\t%d\t%s\n", at.UTC().Format(time.RFC3339), list, side, rank, member)
		n++
	}
	return b.Bytes(), n, rows.Err()
}

// Make writes the record of every finished UTC day that has list members
// and no record yet, oldest first. A day is finished once now is past its
// end. The file is written before the row, so a row always has its file.
func Make(ctx context.Context, db *pgxpool.Pool, dir string, now time.Time) ([]time.Time, error) {
	today := now.UTC().Truncate(24 * time.Hour)
	rows, err := db.Query(ctx, `select distinct (fetched_at at time zone 'UTC')::date from list_members
		where fetched_at < $1 and (fetched_at at time zone 'UTC')::date not in (select day from day_records where kind = $2) order by 1`, today, Lists)
	if err != nil {
		return nil, err
	}
	var days []time.Time
	for rows.Next() {
		var d time.Time
		if err := rows.Scan(&d); err != nil {
			rows.Close()
			return nil, err
		}
		days = append(days, time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC))
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(days) > 0 {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
	}
	var made []time.Time
	for _, d := range days {
		body, n, err := Lines(ctx, db, d)
		if err != nil {
			return made, err
		}
		sum := sha256.Sum256(body)
		name := fmt.Sprintf("%s-%s.tsv", Lists, d.Format("2006-01-02"))
		if err := os.WriteFile(filepath.Join(dir, name), body, 0o644); err != nil {
			return made, err
		}
		if _, err := db.Exec(ctx, `insert into day_records (kind, day, sha256, items, file, made_at) values ($1, $2, $3, $4, $5, $6)
			on conflict do nothing`, Lists, d, hex.EncodeToString(sum[:]), n, name, now); err != nil {
			return made, err
		}
		made = append(made, d)
	}
	return made, nil
}

// Unanchored lists the records whose memo is not confirmed, oldest first.
func Unanchored(ctx context.Context, db *pgxpool.Pool) ([]Day, error) {
	return list(ctx, db, `memo_status <> 'confirmed'`)
}

// Unsettled lists the records left sending or sent.
func Unsettled(ctx context.Context, db *pgxpool.Pool) ([]Day, error) {
	return list(ctx, db, `memo_status in ('sending', 'sent')`)
}

func list(ctx context.Context, db *pgxpool.Pool, where string) ([]Day, error) {
	rows, err := db.Query(ctx, `select day, sha256, items, memo_status from day_records where kind = $1 and `+where+` order by day`, Lists)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Day
	for rows.Next() {
		var d Day
		if err := rows.Scan(&d.Day, &d.SHA256, &d.Items, &d.Status); err != nil {
			return nil, err
		}
		d.Day = time.Date(d.Day.Year(), d.Day.Month(), d.Day.Day(), 0, 0, 0, 0, time.UTC)
		out = append(out, d)
	}
	return out, rows.Err()
}

// Anchor sends day's memo with pub, recording each step as the edition
// memos do: claimed (sending) before anything goes out, sent with its
// signature, confirmed with its slot. A record left in flight is settled
// first and never sent twice. It returns the signature once confirmed.
func Anchor(ctx context.Context, db *pgxpool.Pool, pub *proof.Publisher, day time.Time) (string, error) {
	status, err := Settle(ctx, db, pub.RPC, day)
	if err != nil {
		return "", err
	}
	switch status {
	case "confirmed":
		var sig string
		err := db.QueryRow(ctx, `select memo_signature from day_records where kind = $1 and day = $2`, Lists, day).Scan(&sig)
		return sig, err
	case "unsigned":
	default:
		return "", ErrInFlight
	}
	var sha string
	if err := db.QueryRow(ctx, `select sha256 from day_records where kind = $1 and day = $2`, Lists, day).Scan(&sha); err != nil {
		return "", err
	}
	tag, err := db.Exec(ctx, `update day_records set memo_status = 'sending', publisher = $3, memo_signature = null, memo_last_valid = null
		where kind = $1 and day = $2 and memo_status = 'unsigned'`, Lists, day, pub.Signer.PublicKey().String())
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() == 0 {
		return "", ErrInFlight
	}
	signed := false
	landed, err := pub.Send(ctx, Memo(Lists, day, sha), func(sig string, lastValid uint64) {
		signed = true
		_, _ = db.Exec(ctx, `update day_records set memo_status = 'sent', memo_signature = $3, memo_last_valid = $4 where kind = $1 and day = $2`,
			Lists, day, sig, int64(lastValid))
	})
	if err != nil {
		if !signed {
			_, _ = db.Exec(context.WithoutCancel(ctx), `update day_records set memo_status = 'failed' where kind = $1 and day = $2`, Lists, day)
		}
		return "", err
	}
	_, err = db.Exec(ctx, `update day_records set memo_status = 'confirmed', memo_signature = $3, memo_slot = $4, memo_block_time = $5
		where kind = $1 and day = $2`, Lists, day, landed.Signature, int64(landed.Slot), landed.BlockTime)
	return landed.Signature, err
}

// Settle brings day's memo status up to date from Solana and returns it:
// failed, and sending with no signature, become unsigned; sent becomes
// confirmed when it landed, unsigned when its blockhash expired without
// it, and stays sent while it may still land.
func Settle(ctx context.Context, db *pgxpool.Pool, rpc proof.RPC, day time.Time) (string, error) {
	var status string
	var sig *string
	var lastValid *int64
	if err := db.QueryRow(ctx, `select memo_status, memo_signature, memo_last_valid from day_records where kind = $1 and day = $2`,
		Lists, day).Scan(&status, &sig, &lastValid); err != nil {
		return "", fmt.Errorf("record of %s: %w", day.Format("2006-01-02"), err)
	}
	if status == "unsigned" || status == "confirmed" {
		return status, nil
	}
	reset := func() (string, error) {
		_, err := db.Exec(ctx, `update day_records set memo_status = 'unsigned', memo_signature = null, memo_last_valid = null
			where kind = $1 and day = $2 and memo_status = $3`, Lists, day, status)
		return "unsigned", err
	}
	if sig == nil || *sig == "" {
		return reset()
	}
	lv := uint64(0)
	if lastValid != nil && *lastValid > 0 {
		lv = uint64(*lastValid)
	}
	out, l, err := proof.Recheck(ctx, rpc, *sig, lv)
	if err != nil {
		return status, err
	}
	switch out {
	case proof.OnChain:
		_, err := db.Exec(ctx, `update day_records set memo_status = 'confirmed', memo_slot = $3, memo_block_time = $4 where kind = $1 and day = $2`,
			Lists, day, int64(l.Slot), l.BlockTime)
		return "confirmed", err
	case proof.Dropped, proof.FailedOnChain:
		return reset()
	}
	return status, nil
}

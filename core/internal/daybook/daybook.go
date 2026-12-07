// Package daybook is the daily record: once a UTC day is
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
	Kind   string
	Day    time.Time
	SHA256 string
	Items  int
	Status string
}

// Memo is the text sent for kind's record of day.
func Memo(kind string, day time.Time, sha string) string {
	return fmt.Sprintf("%s:v1:%s:%s:%s", app.SlugOn(day), kind, day.UTC().Format("2006-01-02"), sha)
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
	fmt.Fprintf(&b, "%s lists v1 %s\n", app.SlugOn(from), from.Format("2006-01-02"))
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

// Kind is one feature's daily record: the finished days it has with no
// record yet, and the record of one day. Each feature reads its own tables.
type Kind struct {
	Name  string
	Ext   string // the file's ending; "tsv" when empty
	Days  func(ctx context.Context, db *pgxpool.Pool, today time.Time) ([]time.Time, error)
	Lines func(ctx context.Context, db *pgxpool.Pool, day time.Time) ([]byte, int, error)
}

// ListsKind is the record of CoinGecko's lists as recorded.
var ListsKind = Kind{Name: Lists, Lines: Lines, Days: func(ctx context.Context, db *pgxpool.Pool, today time.Time) ([]time.Time, error) {
	return DaysOf(ctx, db, `select distinct (fetched_at at time zone 'UTC')::date from list_members
		where fetched_at < $1 and (fetched_at at time zone 'UTC')::date not in (select day from day_records where kind = $2) order by 1`, today, Lists)
}}

// DaysOf runs a query of dates and returns them as UTC midnights.
func DaysOf(ctx context.Context, db *pgxpool.Pool, sql string, args ...any) ([]time.Time, error) {
	rows, err := db.Query(ctx, sql, args...)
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
	return days, rows.Err()
}

// Make writes the record of every finished UTC day that has no record yet,
// for each kind, oldest first. A day is finished once now is past its end.
// The file is written before the row, so a row always has its file. With no
// kinds it makes the lists record.
func Make(ctx context.Context, db *pgxpool.Pool, dir string, now time.Time, kinds ...Kind) ([]Day, error) {
	if len(kinds) == 0 {
		kinds = []Kind{ListsKind}
	}
	var made []Day
	for _, k := range kinds {
		m, err := makeKind(ctx, db, dir, now, k)
		made = append(made, m...)
		if err != nil {
			return made, err
		}
	}
	return made, nil
}

func makeKind(ctx context.Context, db *pgxpool.Pool, dir string, now time.Time, k Kind) ([]Day, error) {
	days, err := k.Days(ctx, db, now.UTC().Truncate(24*time.Hour))
	if err != nil {
		return nil, err
	}
	if len(days) > 0 {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
	}
	var made []Day
	for _, d := range days {
		body, n, err := k.Lines(ctx, db, d)
		if err != nil {
			return made, err
		}
		sum := sha256.Sum256(body)
		ext := k.Ext
		if ext == "" {
			ext = "tsv"
		}
		name := fmt.Sprintf("%s-%s.%s", k.Name, d.Format("2006-01-02"), ext)
		if err := os.WriteFile(filepath.Join(dir, name), body, 0o644); err != nil {
			return made, err
		}
		if _, err := db.Exec(ctx, `insert into day_records (kind, day, sha256, items, file, made_at) values ($1, $2, $3, $4, $5, $6)
			on conflict do nothing`, k.Name, d, hex.EncodeToString(sum[:]), n, name, now); err != nil {
			return made, err
		}
		made = append(made, Day{Kind: k.Name, Day: d, SHA256: hex.EncodeToString(sum[:]), Items: n, Status: "unsigned"})
	}
	return made, nil
}

// Unanchored lists the records whose memo is not confirmed, oldest first,
// every kind.
func Unanchored(ctx context.Context, db *pgxpool.Pool) ([]Day, error) {
	return list(ctx, db, `memo_status <> 'confirmed'`)
}

// Unsettled lists the records left sending or sent.
func Unsettled(ctx context.Context, db *pgxpool.Pool) ([]Day, error) {
	return list(ctx, db, `memo_status in ('sending', 'sent')`)
}

func list(ctx context.Context, db *pgxpool.Pool, where string) ([]Day, error) {
	rows, err := db.Query(ctx, `select kind, day, sha256, items, memo_status from day_records where `+where+` order by day, kind`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Day
	for rows.Next() {
		var d Day
		if err := rows.Scan(&d.Kind, &d.Day, &d.SHA256, &d.Items, &d.Status); err != nil {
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
func Anchor(ctx context.Context, db *pgxpool.Pool, pub *proof.Publisher, kind string, day time.Time) (string, error) {
	status, err := Settle(ctx, db, pub.RPC, kind, day)
	if err != nil {
		return "", err
	}
	switch status {
	case "confirmed":
		var sig string
		err := db.QueryRow(ctx, `select memo_signature from day_records where kind = $1 and day = $2`, kind, day).Scan(&sig)
		return sig, err
	case "unsigned":
	default:
		return "", ErrInFlight
	}
	var sha string
	if err := db.QueryRow(ctx, `select sha256 from day_records where kind = $1 and day = $2`, kind, day).Scan(&sha); err != nil {
		return "", err
	}
	tag, err := db.Exec(ctx, `update day_records set memo_status = 'sending', publisher = $3, memo_signature = null, memo_last_valid = null
		where kind = $1 and day = $2 and memo_status = 'unsigned'`, kind, day, pub.Signer.PublicKey().String())
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() == 0 {
		return "", ErrInFlight
	}
	signed := false
	landed, err := pub.Send(ctx, Memo(kind, day, sha), func(sig string, lastValid uint64) {
		signed = true
		_, _ = db.Exec(ctx, `update day_records set memo_status = 'sent', memo_signature = $3, memo_last_valid = $4 where kind = $1 and day = $2`,
			kind, day, sig, int64(lastValid))
	})
	if err != nil {
		if !signed {
			_, _ = db.Exec(context.WithoutCancel(ctx), `update day_records set memo_status = 'failed' where kind = $1 and day = $2`, kind, day)
		}
		return "", err
	}
	_, err = db.Exec(ctx, `update day_records set memo_status = 'confirmed', memo_signature = $3, memo_slot = $4, memo_block_time = $5
		where kind = $1 and day = $2`, kind, day, landed.Signature, int64(landed.Slot), landed.BlockTime)
	return landed.Signature, err
}

// Settle brings day's memo status up to date from Solana and returns it:
// failed, and sending with no signature, become unsigned; sent becomes
// confirmed when it landed, unsigned when its blockhash expired without
// it, and stays sent while it may still land.
func Settle(ctx context.Context, db *pgxpool.Pool, rpc proof.RPC, kind string, day time.Time) (string, error) {
	var status string
	var sig *string
	var lastValid *int64
	if err := db.QueryRow(ctx, `select memo_status, memo_signature, memo_last_valid from day_records where kind = $1 and day = $2`,
		kind, day).Scan(&status, &sig, &lastValid); err != nil {
		return "", fmt.Errorf("%s record of %s: %w", kind, day.Format("2006-01-02"), err)
	}
	if status == "unsigned" || status == "confirmed" {
		return status, nil
	}
	reset := func() (string, error) {
		_, err := db.Exec(ctx, `update day_records set memo_status = 'unsigned', memo_signature = null, memo_last_valid = null
			where kind = $1 and day = $2 and memo_status = $3`, kind, day, status)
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
			kind, day, int64(l.Slot), l.BlockTime)
		return "confirmed", err
	case proof.Dropped, proof.FailedOnChain:
		return reset()
	}
	return status, nil
}

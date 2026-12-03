package editions

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/half-life/core/internal/proof"
)

// ErrAnchored is returned for an edition whose memo is confirmed.
var ErrAnchored = errors.New("this edition's memo is already on Solana")

// ErrInFlight is returned while a memo sent earlier may still land.
var ErrInFlight = errors.New("this edition's memo was sent and may still land; it is checked again on the next pass")

// Anchor writes edition id's memo to Solana with pub and records each step
// on the edition: sent (with the signature and the blockhash's last valid
// height, as soon as they are known), then confirmed with its slot and
// block time. An edition left sending, sent or failed is settled first
// (Settle): a memo that landed is recorded as confirmed and never sent
// twice; one that never landed is sent again.
func Anchor(ctx context.Context, db *pgxpool.Pool, pub *proof.Publisher, id int) error {
	status, err := Settle(ctx, db, pub.RPC, id)
	if err != nil {
		return err
	}
	switch status {
	case "confirmed":
		return ErrAnchored
	case "unsigned":
	default:
		return ErrInFlight
	}
	var sha string
	if err := db.QueryRow(ctx, `select dataset_sha256 from editions where id = $1`, id).Scan(&sha); err != nil {
		return fmt.Errorf("edition %d: %w", id, err)
	}
	publisher := pub.Signer.PublicKey().String()
	// claim the edition before anything is sent, so two presses never send twice
	tag, err := db.Exec(ctx, `update editions set memo_status = 'sending', publisher = $2, memo_signature = null, memo_last_valid = null
		where id = $1 and memo_status = 'unsigned'`, id, publisher)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrInFlight
	}
	signed := false
	landed, err := pub.Send(ctx, Memo(id, sha), func(sig string, lastValid uint64) {
		signed = true
		_, _ = db.Exec(ctx, `update editions set memo_status = 'sent', memo_signature = $2, memo_last_valid = $3 where id = $1`, id, sig, int64(lastValid))
	})
	if err != nil {
		if !signed {
			// nothing went out: the edition may be sent again
			_, _ = db.Exec(context.WithoutCancel(ctx), `update editions set memo_status = 'failed' where id = $1`, id)
		}
		// once signed, it stays sent until Settle sees it land or expire
		return err
	}
	_, err = db.Exec(ctx, `update editions set memo_status = 'confirmed', memo_signature = $2, memo_slot = $3, memo_block_time = $4 where id = $1`,
		id, landed.Signature, int64(landed.Slot), landed.BlockTime)
	return err
}

// Settle brings an edition's memo status up to date from Solana and
// returns it: sending with no signature and failed (nothing went out, or
// it failed on chain) become unsigned; sent becomes confirmed when the
// memo landed, unsigned when its blockhash expired without it, and stays
// sent while it may still land.
func Settle(ctx context.Context, db *pgxpool.Pool, rpc proof.RPC, id int) (string, error) {
	var status string
	var sig *string
	var lastValid *int64
	if err := db.QueryRow(ctx, `select memo_status, memo_signature, memo_last_valid from editions where id = $1`, id).Scan(&status, &sig, &lastValid); err != nil {
		return "", fmt.Errorf("edition %d: %w", id, err)
	}
	if status == "unsigned" || status == "confirmed" {
		return status, nil
	}
	reset := func() (string, error) {
		_, err := db.Exec(ctx, `update editions set memo_status = 'unsigned', memo_signature = null, memo_last_valid = null where id = $1 and memo_status = $2`, id, status)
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
		_, err := db.Exec(ctx, `update editions set memo_status = 'confirmed', memo_slot = $2, memo_block_time = $3 where id = $1`, id, int64(l.Slot), l.BlockTime)
		return "confirmed", err
	case proof.Dropped, proof.FailedOnChain:
		return reset()
	}
	return status, nil
}

// Unsettled lists the editions left sending or sent, oldest first.
func Unsettled(ctx context.Context, db *pgxpool.Pool) ([]int, error) {
	return ids(ctx, db, `select id from editions where memo_status in ('sending', 'sent') order by id`)
}

// Unanchored lists the editions whose memo is not confirmed, oldest first.
func Unanchored(ctx context.Context, db *pgxpool.Pool) ([]int, error) {
	return ids(ctx, db, `select id from editions where memo_status <> 'confirmed' order by id`)
}

func ids(ctx context.Context, db *pgxpool.Pool, q string) ([]int, error) {
	rows, err := db.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

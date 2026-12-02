package editions

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/half-life/core/internal/proof"
)

// ErrAnchored is returned for an edition whose memo was already sent.
var ErrAnchored = errors.New("this edition's memo was already sent")

// Anchor writes edition id's memo to Solana with pub and records each step
// on the edition: sent (with the signature, as soon as it is known), then
// confirmed with its slot and block time, or failed. An edition is anchored
// once; a failed memo leaves the edition published without proof.
func Anchor(ctx context.Context, db *pgxpool.Pool, pub *proof.Publisher, id int) error {
	var sha, status string
	if err := db.QueryRow(ctx, `select dataset_sha256, memo_status from editions where id = $1`, id).Scan(&sha, &status); err != nil {
		return fmt.Errorf("edition %d: %w", id, err)
	}
	if status != "unsigned" {
		return ErrAnchored
	}
	publisher := pub.Signer.PublicKey().String()
	// claim the edition before anything is sent, so two presses never send twice
	tag, err := db.Exec(ctx, `update editions set memo_status = 'sending', publisher = $2 where id = $1 and memo_status = 'unsigned'`, id, publisher)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrAnchored
	}
	landed, err := pub.Send(ctx, Memo(id, sha), func(sig string) {
		_, _ = db.Exec(ctx, `update editions set memo_status = 'sent', memo_signature = $2 where id = $1`, id, sig)
	})
	if err != nil {
		_, _ = db.Exec(context.WithoutCancel(ctx), `update editions set memo_status = 'failed' where id = $1`, id)
		return err
	}
	_, err = db.Exec(ctx, `update editions set memo_status = 'confirmed', memo_signature = $2, memo_slot = $3, memo_block_time = $4 where id = $1`,
		id, landed.Signature, int64(landed.Slot), landed.BlockTime)
	return err
}

// Unanchored lists the editions whose memo was never sent, oldest first.
func Unanchored(ctx context.Context, db *pgxpool.Pool) ([]int, error) {
	rows, err := db.Query(ctx, `select id from editions where memo_status = 'unsigned' order by id`)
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

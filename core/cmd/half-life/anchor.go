package main

import (
	"context"
	"fmt"
	"strconv"

	"github.com/mide-clp/half-life/core/internal/editions"
	"github.com/mide-clp/half-life/core/internal/links"
	"github.com/mide-clp/half-life/core/internal/store"
)

// runAnchor is the operator's proof run: it sends the memo of one edition
// (or of every edition not yet anchored, with "pending") using the key in
// PUBLISHER_KEY_FILE on HALFLIFE_CLUSTER. Nothing else sends a mainnet
// memo unless HALFLIFE_AUTO_ANCHOR=true.
func runAnchor(ctx context.Context, cfg Config, args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: half-life anchor EDITION|pending")
	}
	pub, err := loadPublisher(ctx, cfg)
	if err != nil {
		return err
	}
	if pub == nil {
		return fmt.Errorf("no publisher key: PUBLISHER_KEY_FILE is not set, or its file is missing or empty; no memo can be sent")
	}
	db, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	var ids []int
	if args[0] == "pending" {
		if ids, err = editions.Unanchored(ctx, db); err != nil {
			return err
		}
	} else {
		id, err := strconv.Atoi(args[0])
		if err != nil {
			return fmt.Errorf("edition %q is not a number", args[0])
		}
		ids = []int{id}
	}
	for _, id := range ids {
		if err := editions.Anchor(ctx, db, pub.pub, id); err != nil {
			return fmt.Errorf("edition %d: %w", id, err)
		}
		var sig string
		_ = db.QueryRow(ctx, `select memo_signature from editions where id = $1`, id).Scan(&sig)
		fmt.Printf("edition %d anchored on %s: %s\n", id, pub.cluster, links.TxLink(sig, pub.cluster))
	}
	return nil
}

//go:build tools

package main

import "context"

// runProbes runs the one-off checks against CoinGecko used while building.
// They are in a build with the tools tag only: go run -tags tools ./cmd/half-life probe NAME
func runProbes(ctx context.Context, cfg Config, args []string) error {
	var err error
	if len(args) > 0 && args[0] == "old" {
		err = runProbeOld(ctx, cfg)
	} else if len(args) > 0 && args[0] == "range" {
		err = runProbeRange(ctx, cfg)
	} else if len(args) > 0 && args[0] == "card" {
		err = runProbeCard(ctx, cfg)
	} else if len(args) > 0 && args[0] == "backfill" {
		err = runProbeBackfill(ctx, cfg)
	} else if len(args) > 0 && args[0] == "buyers" {
		err = runProbeBuyers(ctx, cfg, "/tmp/buyers")
	} else if len(args) > 0 && args[0] == "lists" {
		err = runProbeLists(ctx, cfg)
	} else if len(args) > 0 && args[0] == "map2" {
		err = runProbeMap2(ctx, cfg)
	} else if len(args) > 0 && args[0] == "map" {
		err = runProbeMap(ctx, cfg)
	} else if len(args) > 0 && args[0] == "wide" {
		err = runProbeWide(ctx, cfg)
	} else {
		err = runProbe(ctx, cfg)
	}
	return err
}

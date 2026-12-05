// Command half-life is the whole service: migrations on start, the
// background loops, the read API and the static web app. Subcommands:
//
//	half-life            serve (the default)
//	half-life synth DIR  write the synthetic recording set
//	half-life record DIR write a recording set from the database
//	half-life memodrill  send one memo on a local test validator with a key made in memory
//	half-life anchor ID  the operator's proof run: send edition ID's memo (or "pending")
package main

import (
	"context"
	"errors"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	log.SetFlags(log.LstdFlags | log.LUTC)
	time.Local = time.UTC // every time the app prints or serves is UTC
	args := os.Args[1:]
	cmd := "serve"
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cfg := loadConfig()
	var err error
	switch cmd {
	case "serve":
		// a replay copy hands over to live when the key appears
		for err = runServe(ctx, cfg); errors.Is(err, ErrGoLive); err = runServe(ctx, cfg) {
			cfg = loadConfig()
		}
	case "record":
		dir := "../fixtures/recorded"
		if len(args) > 0 {
			dir = args[0]
		}
		err = runRecord(ctx, cfg, dir)
	case "anchor":
		err = runAnchor(ctx, cfg, args)
	case "memodrill":
		err = runMemoDrill(ctx)
	case "probe":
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
	case "tables":
		err = runTables(ctx, cfg)
	case "synth":
		dir := "../fixtures/synthetic"
		if len(args) > 0 {
			dir = args[0]
		}
		err = runSynth(dir)
	default:
		log.Fatalf("unknown command %q", cmd)
	}
	if err != nil {
		log.Fatal(err)
	}
}

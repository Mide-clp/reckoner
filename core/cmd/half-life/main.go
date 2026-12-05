// Command half-life is the whole service: migrations on start, the
// background loops, the read API and the static web app. Subcommands:
//
//	half-life            serve (the default)
//	half-life memodrill  send one memo on a local test validator with a key made in memory
//	half-life anchor ID  the operator's proof run: send edition ID's memo (or "pending")
//	half-life freeze FROM TO  freeze an edition of Lists and Narratives for the days FROM to TO (YYYY-MM-DD)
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
		// a copy without its key shows the setup page, and starts by itself
		// once the key appears
		for err = runServe(ctx, cfg); errors.Is(err, ErrGoLive); err = runServe(ctx, cfg) {
			cfg = loadConfig()
		}
	case "anchor":
		err = runAnchor(ctx, cfg, args)
	case "freeze":
		err = runFreezeRange(ctx, cfg, args)
	case "launchpads":
		err = runLaunchpads(ctx, cfg)
	case "memodrill":
		err = runMemoDrill(ctx)
	case "probe":
		err = runProbes(ctx, cfg, args)
	default:
		log.Fatalf("unknown command %q", cmd)
	}
	if err != nil {
		log.Fatal(err)
	}
}

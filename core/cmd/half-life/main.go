// Command half-life is the whole service: migrations on start, the
// background loops, the read API and the static web app. Subcommands:
//
//	half-life            serve (the default)
//	half-life synth DIR  write the synthetic recording set
//	half-life record DIR write a recording set from the database
//	half-life freeze     freeze an edition now
package main

import (
	"log"
	"os"
)

func main() {
	log.SetFlags(log.LstdFlags | log.LUTC)
	args := os.Args[1:]
	cmd := "serve"
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	var err error
	switch cmd {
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

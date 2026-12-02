package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/mide-clp/half-life/core/internal/store"
	"github.com/mide-clp/half-life/core/internal/synth"
)

// runSynth writes the synthetic recording set to dir.
func runSynth(dir string) error {
	files, m := synth.Make(synth.Default)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	m.Files = map[string]string{}
	for name, rows := range files {
		sum, err := store.WriteRows(dir, name, rows)
		if err != nil {
			return err
		}
		m.Files[name+".json.gz"] = sum
	}
	b, _ := json.MarshalIndent(m, "", "  ")
	if err := os.WriteFile(filepath.Join(dir, "set.json"), append(b, '\n'), 0o644); err != nil {
		return err
	}
	fmt.Printf("synthetic set written to %s: %d launches, %d readings\n", dir, m.Rows["launches"], m.Rows["observations"])
	return nil
}

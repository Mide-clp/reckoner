package main

import (
	"os"
	"path/filepath"
	"testing"
)

// A key file is read under its current name, or under its earlier name
// when only that file exists; a new one is made under the current name.
func TestKeyFileName(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("KEYS_DIR", dir)
	if got := keyFile("reckoner_publisher.json", "half_life_publisher.json"); got != filepath.Join(dir, "reckoner_publisher.json") {
		t.Errorf("no file yet: %s", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "halflife_admin_token"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RECKONER_ADMIN_TOKEN_FILE", "")
	if got := adminTokenPath(); got != filepath.Join(dir, "halflife_admin_token") {
		t.Errorf("only the earlier file: %s", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "reckoner_admin_token"), []byte("y"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := adminTokenPath(); got != filepath.Join(dir, "reckoner_admin_token") {
		t.Errorf("both files: %s", got)
	}
}

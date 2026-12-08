package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mide-clp/reckoner/core/internal/testdb"
)

// TestSetupGoesLiveWhenTheKeyAppears: a copy started with an empty keys
// folder serves only the setup page, then starts the app as soon as a
// CoinGecko key file is filled in, with no rebuild (the key here is fake;
// nothing is called before the handover).
func TestSetupGoesLiveWhenTheKeyAppears(t *testing.T) {
	db := testdb.Open(t)
	keysDir := t.TempDir()
	t.Setenv("KEYS_DIR", keysDir)
	t.Setenv("DATA_DIR", t.TempDir())
	t.Setenv("COINGECKO_API_KEY", "")
	t.Setenv("COINGECKO_API_KEY_FILE", "")
	t.Setenv("RECKONER_ADMIN_TOKEN", "")
	t.Setenv("HALFLIFE_ADMIN_TOKEN", "")
	keyWatch = 200 * time.Millisecond
	tryKey = func(context.Context, string) error { return nil } // makes no call
	cfg := loadConfig()
	cfg.DatabaseURL = db.Config().ConnString()
	cfg.Addr = "127.0.0.1:0"
	if cfg.Live() {
		t.Fatal("live with an empty keys folder")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- runServe(ctx, cfg) }()
	time.Sleep(time.Second) // the setup page is up
	select {
	case err := <-done:
		t.Fatalf("setup ended early: %v", err)
	default:
	}
	// the admin token was made quietly in the keys folder
	if b, err := os.ReadFile(filepath.Join(keysDir, "reckoner_admin_token")); err != nil || len(b) < 40 {
		t.Errorf("admin token: %v", err)
	}
	if err := os.WriteFile(filepath.Join(keysDir, "coingecko_api_key"), []byte("CG-fake-key-for-the-test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if !errors.Is(err, ErrGoLive) {
			t.Fatalf("setup ended with %v, want ErrGoLive", err)
		}
	case <-time.After(45 * time.Second): // the full suite runs packages side by side
		t.Fatal("setup did not hand over to live")
	}
	if !loadConfig().Live() {
		t.Error("the new config is not live")
	}
}

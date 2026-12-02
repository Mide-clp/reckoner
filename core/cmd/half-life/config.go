package main

import (
	"os"
	"strings"
)

// Config is read from the environment once at start.
type Config struct {
	DatabaseURL      string
	Addr             string
	Fixtures         string
	WebDir           string
	EditionsDir      string
	CoinGeckoKey     string
	SolanaRPC        string
	PublisherKeyFile string
	Cluster          string // the cluster the publisher key signs on: devnet or mainnet-beta
	AdminToken       string
}

func env(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

// secret reads NAME_FILE when set, else NAME.
func secret(name string) string {
	if p := strings.TrimSpace(os.Getenv(name + "_FILE")); p != "" {
		if b, err := os.ReadFile(p); err == nil {
			return strings.TrimSpace(string(b))
		}
	}
	return strings.TrimSpace(os.Getenv(name))
}

func loadConfig() Config {
	return Config{
		DatabaseURL:      env("DATABASE_URL", ""),
		Addr:             env("HALFLIFE_ADDR", ":8802"),
		Fixtures:         env("HALFLIFE_FIXTURES", "../fixtures"),
		WebDir:           env("HALFLIFE_WEB", "../web/build"),
		EditionsDir:      env("HALFLIFE_EDITIONS", "../editions"),
		CoinGeckoKey:     secret("COINGECKO_API_KEY"),
		SolanaRPC:        env("SOLANA_RPC_URL", "https://api.mainnet-beta.solana.com"),
		PublisherKeyFile: env("PUBLISHER_KEY_FILE", ""),
		Cluster:          env("HALFLIFE_CLUSTER", ""),
		AdminToken:       secret("HALFLIFE_ADMIN_TOKEN"),
	}
}

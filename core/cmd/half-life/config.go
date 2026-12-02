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
	SolanaRPC        string // reads and the publisher; may carry its own key, never served or logged
	BrowserRPC       string // the public RPC the browser's Verify reads
	AutoAnchor       bool   // send each new edition's memo after the Monday freeze
	TrustProxy       bool   // behind our own TLS proxy: read X-Forwarded-For
	Domain           string // the public host, named in the sign-in message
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
		SolanaRPC:        secretOr("SOLANA_RPC_URL", PublicMainnetRPC),
		BrowserRPC:       env("HALFLIFE_BROWSER_RPC", ""),
		AutoAnchor:       env("HALFLIFE_AUTO_ANCHOR", "") == "true",
		TrustProxy:       env("HALFLIFE_TRUST_PROXY", "") == "true",
		Domain:           env("HALFLIFE_DOMAIN", ""),
		PublisherKeyFile: env("PUBLISHER_KEY_FILE", ""),
		Cluster:          env("HALFLIFE_CLUSTER", ""),
		AdminToken:       secret("HALFLIFE_ADMIN_TOKEN"),
	}
}

// PublicMainnetRPC is the public mainnet endpoint, used when no RPC URL is
// configured and for the browser's Verify.
const PublicMainnetRPC = "https://api.mainnet-beta.solana.com"

// secretOr is secret(name), or def when neither NAME_FILE nor NAME is set.
func secretOr(name, def string) string {
	if v := secret(name); v != "" {
		return v
	}
	return def
}

// browserRPC is the public RPC for a cluster's Verify in the browser.
func (c Config) browserRPC(cluster string) string {
	if c.BrowserRPC != "" {
		return c.BrowserRPC
	}
	if cluster == "devnet" {
		return "https://api.devnet.solana.com"
	}
	return PublicMainnetRPC
}

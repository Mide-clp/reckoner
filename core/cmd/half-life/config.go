package main

import (
	"os"
	"strings"

	"github.com/mide-clp/half-life/core/internal/keys"
)

// Config is read from the environment at start. The keys are not: they are
// read from their files again before every use (see package keys), so the
// operator can paste a key in, or change it, while the service runs.
type Config struct {
	DatabaseURL      string
	Addr             string
	Fixtures         string
	WebDir           string
	EditionsDir      string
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

// CGKey is the CoinGecko key as its file holds it now; "" when absent.
func (Config) CGKey() string { return keys.Value("COINGECKO_API_KEY") }

// RPC is the mainnet RPC URL for reads and the publisher as its file holds
// it now, else the public endpoint. It may carry its own key: never served
// or logged.
func (Config) RPC() string { return keys.Or("SOLANA_RPC_URL", PublicMainnetRPC) }

// Live says whether this copy collects: a CoinGecko key file is configured
// (it may still be empty; the loops then wait for it) or a key is set.
func (c Config) Live() bool {
	return strings.TrimSpace(os.Getenv("COINGECKO_API_KEY_FILE")) != "" || c.CGKey() != ""
}

// secrets are the values no response, log or recording may hold, as the
// key files hold them now.
func (c Config) secrets() []string {
	rpc := c.RPC()
	return []string{c.CGKey(), c.AdminToken, rpc, rpcKey(rpc)}
}

func loadConfig() Config {
	return Config{
		DatabaseURL:      env("DATABASE_URL", ""),
		Addr:             env("HALFLIFE_ADDR", ":8802"),
		Fixtures:         env("HALFLIFE_FIXTURES", "../fixtures"),
		WebDir:           env("HALFLIFE_WEB", "../web/build"),
		EditionsDir:      env("HALFLIFE_EDITIONS", "../editions"),
		BrowserRPC:       env("HALFLIFE_BROWSER_RPC", ""),
		AutoAnchor:       env("HALFLIFE_AUTO_ANCHOR", "") == "true",
		TrustProxy:       env("HALFLIFE_TRUST_PROXY", "") == "true",
		Domain:           env("HALFLIFE_DOMAIN", ""),
		PublisherKeyFile: env("PUBLISHER_KEY_FILE", ""),
		Cluster:          env("HALFLIFE_CLUSTER", ""),
		AdminToken:       keys.Value("HALFLIFE_ADMIN_TOKEN"),
	}
}

// PublicMainnetRPC is the public mainnet endpoint, used when no RPC URL is
// configured and for the browser's Verify.
const PublicMainnetRPC = "https://api.mainnet-beta.solana.com"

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

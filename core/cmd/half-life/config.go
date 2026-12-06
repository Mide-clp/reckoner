package main

import (
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/mide-clp/longtail-platform/go/datadir"

	"github.com/mide-clp/half-life/core/internal/keys"
)

// Config is read from the environment at start. The keys are not: they are
// read from their files again before every use (see package keys), so the
// operator can paste a key in, or change it, while the service runs.
type Config struct {
	DatabaseURL      string
	Addr             string
	WebDir           string
	EditionsDir      string
	RecordsDir       string // the daily record files whose hashes go to Solana
	BrowserRPC       string // the public RPC the browser's Verify reads
	AutoAnchor       bool   // send each new edition's memo after the Monday freeze and each day's record at 00:05, when the balance pays (default on; HALFLIFE_AUTO_ANCHOR=false turns it off)
	TrustProxy       bool   // behind our own TLS proxy: read X-Forwarded-For
	Domain           string // the public host, named in the sign-in message
	PublisherKeyFile string // made on first start in live mode when missing
	Cluster          string // the cluster the publisher key signs on (default mainnet-beta)
	AdminToken       string
	AdminWallets     []string // Solana addresses whose sign-in opens the admin page (HALFLIFE_ADMIN_WALLETS, comma-separated)
	DailyCalls       int      // CoinGecko calls a day for the whole app, across loops (HALFLIFE_DAILY_CALLS)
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

// Live says whether this copy collects: the CoinGecko key has a value.
// Without one the app serves the setup page and watches for the key.
func (c Config) Live() bool { return c.CGKey() != "" }

// secrets are the values no response or log may hold, as the
// key files hold them now.
func (c Config) secrets() []string {
	rpc := c.RPC()
	return []string{c.CGKey(), c.AdminToken, rpc, rpcKey(rpc)}
}

func loadConfig() Config {
	return Config{
		DatabaseURL:      env("DATABASE_URL", ""),
		Addr:             env("HALFLIFE_ADDR", ":8802"),
		WebDir:           env("HALFLIFE_WEB", "../web/build"),
		EditionsDir:      env("HALFLIFE_EDITIONS", datadir.Path("editions")),
		RecordsDir:       env("HALFLIFE_RECORDS", datadir.Path("records")),
		BrowserRPC:       env("HALFLIFE_BROWSER_RPC", ""),
		AutoAnchor:       env("HALFLIFE_AUTO_ANCHOR", "true") == "true",
		TrustProxy:       env("HALFLIFE_TRUST_PROXY", "") == "true",
		Domain:           env("HALFLIFE_DOMAIN", ""),
		PublisherKeyFile: env("PUBLISHER_KEY_FILE", filepath.Join(datadir.KeysDir(), "half_life_publisher.json")),
		Cluster:          env("HALFLIFE_CLUSTER", "mainnet-beta"),
		AdminToken:       keys.Value("HALFLIFE_ADMIN_TOKEN"),
		AdminWallets:     list(env("HALFLIFE_ADMIN_WALLETS", "")),
		DailyCalls:       atoi(env("HALFLIFE_DAILY_CALLS", "12500"), 12500),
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

// ensureAdminToken makes the operator's admin token on first start when
// none is set: 32 random bytes in the keys folder (halflife_admin_token),
// one log line naming the file, never the value.
func (c *Config) ensureAdminToken() error {
	if c.AdminToken != "" {
		return nil
	}
	path := keys.PathOf("HALFLIFE_ADMIN_TOKEN")
	if _, _, err := datadir.EnsureSecret(path, 32, slog.Default()); err != nil && err != datadir.ErrEmptyKeyFile {
		return err
	}
	c.AdminToken = keys.File(path)
	return nil
}

func atoi(s string, def int) int {
	if n, err := strconv.Atoi(s); err == nil && n > 0 {
		return n
	}
	return def
}

// rpcKey is the key an RPC URL carries in its api-key parameter, if any:
// a secret on its own, never served or logged.
func rpcKey(u string) string {
	if i := strings.Index(u, "api-key="); i >= 0 {
		k := u[i+len("api-key="):]
		if j := strings.IndexAny(k, "&#"); j >= 0 {
			k = k[:j]
		}
		return k
	}
	return ""
}

// list splits a comma-separated setting, dropping blanks.
func list(v string) []string {
	var out []string
	for _, x := range strings.Split(v, ",") {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

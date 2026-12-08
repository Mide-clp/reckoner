package main

import (
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/mide-clp/longtail-platform/go/datadir"

	"github.com/mide-clp/reckoner/core/internal/keys"
)

// Config is read from the environment at start. The keys are not: they are
// read from their files again before every use (see package keys). Thus
// the operator can add or change a key while the service runs.
type Config struct {
	DatabaseURL      string
	Addr             string
	WebDir           string
	RecordsDir       string // the daily record files whose hashes go to Solana
	BrowserRPC       string // the public RPC the browser's Verify reads
	AutoAnchor       bool   // sends each new edition's memo at 00:20 UTC when the balance pays. Default on (RECKONER_AUTO_ANCHOR).
	TrustProxy       bool   // behind our own TLS proxy: read X-Forwarded-For
	Domain           string // the public host, named in the sign-in message
	PublisherKeyFile string // made on first start in live mode when missing
	Cluster          string // the cluster the publisher key signs on (default mainnet-beta)
	AdminToken       string
	DailyCalls       int // CoinGecko calls a day for the whole app, across loops (RECKONER_DAILY_CALLS)
}

func env(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	// a setting written under the app's first name still counts
	if rest, ok := strings.CutPrefix(k, "RECKONER_"); ok {
		if v := strings.TrimSpace(os.Getenv(formerPrefix + rest)); v != "" {
			return v
		}
	}
	return def
}

// formerPrefix is the settings prefix of the app's first name.
const formerPrefix = "HALFLIFE_"

// adminTokenKey names the admin token and its file in the keys folder.
const adminTokenKey = "RECKONER_ADMIN_TOKEN"

// keyFile is the path of a file in the keys folder: name, or former when
// only a file under that earlier name exists.
func keyFile(name, former string) string {
	p := filepath.Join(datadir.KeysDir(), name)
	if _, err := os.Stat(p); err != nil {
		if old := filepath.Join(datadir.KeysDir(), former); fileExists(old) {
			return old
		}
	}
	return p
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// adminTokenPath is where the admin token's file is: RECKONER_ADMIN_TOKEN_FILE
// when set, else reckoner_admin_token (or the file's earlier name).
func adminTokenPath() string {
	if p := strings.TrimSpace(os.Getenv(adminTokenKey + "_FILE")); p != "" {
		return p
	}
	return keyFile("reckoner_admin_token", "halflife_admin_token")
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
		Addr:             env("RECKONER_ADDR", ":8802"),
		WebDir:           env("RECKONER_WEB", "../web/build"),
		RecordsDir:       env("RECKONER_RECORDS", datadir.Path("records")),
		BrowserRPC:       env("RECKONER_BROWSER_RPC", ""),
		AutoAnchor:       env("RECKONER_AUTO_ANCHOR", "true") == "true",
		TrustProxy:       env("RECKONER_TRUST_PROXY", "") == "true",
		Domain:           env("RECKONER_DOMAIN", ""),
		PublisherKeyFile: env("PUBLISHER_KEY_FILE", keyFile("reckoner_publisher.json", "half_life_publisher.json")),
		Cluster:          env("RECKONER_CLUSTER", "mainnet-beta"),
		AdminToken:       adminToken(),
		DailyCalls:       atoi(env("RECKONER_DAILY_CALLS", "12500"), 12500),
	}
}

// PublicMainnetRPC is the public mainnet endpoint, used when no RPC URL is
// configured. It refuses browsers (403), so the browser's Verify has its own.
const PublicMainnetRPC = "https://api.mainnet-beta.solana.com"

// BrowserMainnetRPC is a public mainnet node that answers browsers.
const BrowserMainnetRPC = "https://solana-rpc.publicnode.com"

// browserRPC is the public RPC for a cluster's Verify in the browser.
func (c Config) browserRPC(cluster string) string {
	if c.BrowserRPC != "" {
		return c.BrowserRPC
	}
	if cluster == "devnet" {
		return "https://api.devnet.solana.com"
	}
	return BrowserMainnetRPC
}

// ensureAdminToken makes the operator's admin token on first start when
// none is set: 32 random bytes in the keys folder (reckoner_admin_token),
// one log line naming the file, never the value.
func (c *Config) ensureAdminToken() error {
	if c.AdminToken != "" {
		return nil
	}
	path := adminTokenPath()
	if _, _, err := datadir.EnsureSecret(path, 32, slog.Default()); err != nil && err != datadir.ErrEmptyKeyFile {
		return err
	}
	c.AdminToken = keys.File(path)
	return nil
}

// adminToken is RECKONER_ADMIN_TOKEN, else its file; "" when neither is set.
func adminToken() string {
	if v := env(adminTokenKey, ""); v != "" {
		return v
	}
	return keys.File(adminTokenPath())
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

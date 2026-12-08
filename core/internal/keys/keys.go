// Package keys reads the service's keys. A key named NAME comes from the
// variable NAME when it is set (a value pasted into .env), else from the
// file NAME_FILE points at, else from the keys folder. The file
// is read again on every call, so a key the operator pastes in (or
// changes) is picked up without a restart; surrounding whitespace and
// newlines are trimmed, and an empty or missing file counts as no key.
package keys

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/mide-clp/longtail-platform/go/datadir"
)

// Value is the key's current value, or "" when there is none: NAME when
// it is set, else NAME_FILE, else the file named after the key in the keys
// folder (KEYS_DIR, default ./data/keys: COINGECKO_API_KEY is read from
// coingecko_api_key).
func Value(name string) string {
	if v := strings.TrimSpace(os.Getenv(name)); v != "" {
		return v
	}
	return File(PathOf(name))
}

// PathOf is where the key's file is looked for.
func PathOf(name string) string {
	if p := strings.TrimSpace(os.Getenv(name + "_FILE")); p != "" {
		return p
	}
	return filepath.Join(datadir.KeysDir(), strings.ToLower(name))
}

// Or is Value, or def when there is none.
func Or(name, def string) string {
	if v := Value(name); v != "" {
		return v
	}
	return def
}

// File is the trimmed content of the file at path; "" when it is missing,
// unreadable or holds only whitespace.
func File(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// Present says whether the key has a value now.
func Present(name string) bool { return Value(name) != "" }

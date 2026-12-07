// Package app holds the app's names. A rename is a change here (and the
// Makefile's BINARY and PROJECT variables), nowhere else.
package app

import (
	"time"

	"github.com/mide-clp/longtail-platform/go/sharecard"
)

// Name is the display name every page, file, embed and sentence uses.
const Name = "Reckoner"

// Slug names the app to outside services (User-Agent), in file names and
// in memos.
const Slug = "reckoner"

// FormerSlug is the label of the days recorded before SlugFrom: their files
// and memos keep it, so they verify as they were sealed.
const FormerSlug = "half-life"

// SlugFrom is the first day recorded under Slug (sealed 8 Dec 2026).
var SlugFrom = time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)

// SlugOn is the label of day's records: files, file names and memos.
func SlugOn(day time.Time) string {
	if day.UTC().Truncate(24 * time.Hour).Before(SlugFrom) {
		return FormerSlug
	}
	return Slug
}

// Version is sent in the User-Agent.
const Version = "0.1"

// UserAgent is the value sent to CoinGecko and Solana RPC.
const UserAgent = Slug + "/" + Version

// MethodVersion is bumped when the counting rules change; every edition
// records the version it was built with.
const MethodVersion = 1

// Attribution is the line that goes wherever CoinGecko data shows.
const Attribution = sharecard.CreditCoinGecko + ". " + sharecard.CreditGeckoTerminal

// AttributionURL is where the attribution links.
const AttributionURL = "https://www.coingecko.com"

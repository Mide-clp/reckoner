// Package app holds the app's names. A rename is a change here (and the
// Makefile's BINARY and PROJECT variables), nowhere else.
package app

import "github.com/mide-clp/longtail-platform/go/sharecard"

// Name is the display name every page, file, embed and sentence uses.
const Name = "Half-Life"

// Slug names the app to outside services (User-Agent) and in memos.
const Slug = "half-life"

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

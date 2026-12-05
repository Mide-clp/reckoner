package collect

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/mide-clp/half-life/core/internal/cg"
)

// Pad is one launchpad as configured: its birth venue comes first in
// Dexes; later venues are where its tokens graduate.
type Pad struct {
	ID, Name string
	Dexes    []string
	Cats     []string // GeckoTerminal category ids that tell it apart on a shared venue
	// MintSuffix tells it apart on a shared venue without a call: its
	// tokens' mint addresses end in it (LetsBonk's end in "bonk")
	MintSuffix string
	Separable  bool
	Note       string
	// Keys are the Solana accounts (Meteora DBC config, LaunchLab platform)
	// its pools name on a shared venue; Other holds the keys nobody named
	Keys  []string
	Other bool
}

// Pads is the launchpad map (F2). The venue ids were checked against
// CoinGecko's Solana dex list on 3 Dec 2026: there is no "raydium-cpmm";
// Raydium's CPMM pools, where LaunchLab tokens graduate, are listed under
// "raydium". LetsBonk launches on its own "letsbonk-fun" venue (its mints
// end in "bonk"; none of 166 LaunchLab launches read on 3 Dec did). A
// shared venue would be told apart by mint suffix, else by category.
var Pads = []Pad{
	{"pump-fun", "pump.fun", []string{"pump-fun", "pumpswap"}, []string{"pump-fun"}, "", true, "", nil, false},
	{"letsbonk", "LetsBonk", []string{"letsbonk-fun", "raydium"}, nil, "", true,
		"LetsBonk launches on its own venue; it is quiet (a few new tokens an hour in December 2026).", nil, false},
	{"meteora-dbc", "Meteora DBC", []string{"meteora-dbc", "meteora-damm-v2"}, nil, "", true, "", nil, false},
	{"raydium-launchlab", "LaunchLab", []string{"raydium-launchlab", "raydium"}, nil, "", true, "", nil, false},
	{"moonshot", "Moonshot", []string{"moonshot"}, nil, "", true, "", nil, false},
}

// Sector is one kept Solana sector (F22).
type Sector struct {
	ID, Name string
	Cats     []string
}

// Sectors is the kept sector list; the ids were checked against
// /coins/categories on 3 Dec 2026 (there is no "solana-defi").
var Sectors = []Sector{
	{"solana-meme", "Memes", []string{"solana-meme-coins"}},
	{"ai-agents", "AI agents", []string{"ai-agents"}},
	{"depin", "DePIN", []string{"depin"}},
	{"gaming", "Gaming", []string{"gaming"}},
	{"defi", "DeFi", []string{"decentralized-finance-defi"}},
	{"pumpfun-ecosystem", "pump.fun ecosystem", []string{"pump-fun"}},
}

// Seed writes the configured map and sectors (idempotent).
func (d *Deps) Seed(ctx context.Context) error {
	for _, p := range Pads {
		if _, err := d.DB.Exec(ctx, `insert into launchpads (id, name, dex_ids, category_ids, separable, note) values ($1, $2, $3, $4, $5, $6)
			on conflict (id) do update set name = excluded.name, dex_ids = excluded.dex_ids, category_ids = excluded.category_ids,
				separable = excluded.separable, note = excluded.note`, p.ID, p.Name, p.Dexes, orEmpty(p.Cats), p.Separable, p.Note); err != nil {
			return err
		}
	}
	for _, s := range Sectors {
		if _, err := d.DB.Exec(ctx, `insert into sectors (id, name, category_ids) values ($1, $2, $3)
			on conflict (id) do update set name = excluded.name, category_ids = excluded.category_ids`, s.ID, s.Name, s.Cats); err != nil {
			return err
		}
	}
	return nil
}

func orEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// Venue is one birth venue and the launchpads born on it.
type Venue struct {
	Dex  string
	Pads []Pad
}

// Venues groups the pads by birth venue, in map order.
func Venues() []Venue {
	var out []Venue
	for _, p := range padList() {
		i := slices.IndexFunc(out, func(v Venue) bool { return v.Dex == p.Dexes[0] })
		if i < 0 {
			out = append(out, Venue{Dex: p.Dexes[0]})
			i = len(out) - 1
		}
		out[i].Pads = append(out[i].Pads, p)
	}
	return out
}

// BySuffix says whether every told-apart pad on v has a mint suffix, so
// Assign needs no token info.
func (v Venue) BySuffix() bool {
	for _, p := range v.Pads {
		if len(p.Cats) > 0 && p.MintSuffix == "" {
			return false
		}
	}
	return true
}

// Assign picks the launchpad of a token born on v from its mint suffix or
// its categories: a pad that matches, else the pad without either. ""
// when none fits.
func (v Venue) Assign(mint string, cats []string) string {
	if len(v.Pads) == 1 {
		return v.Pads[0].ID
	}
	rest := ""
	for _, p := range v.Pads {
		if len(p.Cats) == 0 && p.MintSuffix == "" {
			rest = p.ID
			continue
		}
		if p.MintSuffix != "" && strings.HasSuffix(mint, p.MintSuffix) {
			return p.ID
		}
		for _, c := range cats {
			if slices.Contains(p.Cats, c) {
				return p.ID
			}
		}
	}
	return rest
}

// GradVenue is where pad's tokens graduate ("" when not configured).
func GradVenue(padID string) string {
	for _, p := range padList() {
		if p.ID == padID && len(p.Dexes) > 1 {
			return p.Dexes[1]
		}
	}
	return ""
}

// MapLaunchpads reads CoinGecko's Solana venues and onchain categories and
// stamps the map with the answer; a configured venue CoinGecko does not
// list fails the run by name (F2).
func (d *Deps) MapLaunchpads(ctx context.Context) error {
	c := d.CG.For("launchpads.map")
	known := map[string]bool{}
	var all []cg.Named
	var hash *string
	for page := 1; page <= 5; page++ {
		ds, r, err := c.Dexes(ctx, page)
		if err != nil {
			return err
		}
		if page == 1 {
			hash = hashOf(r)
		}
		for _, x := range ds {
			x.ID = strings.TrimPrefix(x.ID, "solana_")
			known[x.ID] = true
			all = append(all, x)
		}
		if len(ds) == 0 || !cg.More(r) {
			break
		}
	}
	var missing []string
	for _, p := range Pads {
		for _, dex := range p.Dexes {
			if !known[dex] && !slices.Contains(missing, dex) {
				missing = append(missing, dex)
			}
		}
	}
	at := d.now()
	if _, err := d.DB.Exec(ctx, `update launchpads set read_at = $1, resp_hash = $2`, at, hash); err != nil {
		return err
	}
	// every launchpad venue in the list, then the launchpads built on the
	// shared ones; a failure here leaves the list as it was
	if err := d.discover(ctx, all); err != nil {
		return err
	}
	if err := d.NameKeys(ctx); err != nil {
		return err
	}
	if len(missing) > 0 {
		return fmt.Errorf("CoinGecko does not list these venues: %s", strings.Join(missing, ", "))
	}
	return nil
}

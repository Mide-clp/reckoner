package collect

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

// Pad is one launchpad as configured: its birth venue comes first in
// Dexes; later venues are where its tokens graduate.
type Pad struct {
	ID, Name  string
	Dexes     []string
	Cats      []string // CoinGecko categories that tell it apart on a shared venue
	Separable bool
	Note      string
}

// Pads is the launchpad map (F2). Which dex and category ids CoinGecko uses
// is [VERIFY] on day 1; the daily map loop says when a venue is unknown.
var Pads = []Pad{
	{"pump-fun", "pump.fun", []string{"pump-fun", "pumpswap"}, []string{"pump-fun"}, true, ""},
	{"letsbonk", "LetsBonk", []string{"raydium-launchlab"}, []string{"letsbonk-fun-ecosystem"}, true,
		"Shares the Raydium LaunchLab venue; told apart by its CoinGecko category."},
	{"meteora-dbc", "Meteora DBC", []string{"meteora-dbc", "meteora-damm-v2"}, nil, true, ""},
	{"raydium-launchlab", "LaunchLab", []string{"raydium-launchlab", "raydium-cpmm"}, nil, true,
		"LaunchLab launches not made through LetsBonk."},
	{"moonshot", "Moonshot", []string{"moonshot"}, nil, true, ""},
}

// Sector is one kept Solana sector (F22).
type Sector struct {
	ID, Name string
	Cats     []string
}

// Sectors is the kept sector list [VERIFY the category ids on day 1].
var Sectors = []Sector{
	{"solana-meme", "Memes", []string{"solana-meme-coins"}},
	{"ai-agents", "AI agents", []string{"ai-agents"}},
	{"depin", "DePIN", []string{"depin"}},
	{"gaming", "Gaming", []string{"gaming"}},
	{"defi", "DeFi", []string{"solana-defi"}},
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
	for _, p := range Pads {
		i := slices.IndexFunc(out, func(v Venue) bool { return v.Dex == p.Dexes[0] })
		if i < 0 {
			out = append(out, Venue{Dex: p.Dexes[0]})
			i = len(out) - 1
		}
		out[i].Pads = append(out[i].Pads, p)
	}
	return out
}

// Assign picks the launchpad of a token born on v from its CoinGecko
// categories: a pad whose category matches, else the pad without
// categories. "" when none fits.
func (v Venue) Assign(cats []string) string {
	if len(v.Pads) == 1 {
		return v.Pads[0].ID
	}
	rest := ""
	for _, p := range v.Pads {
		if len(p.Cats) == 0 {
			rest = p.ID
			continue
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
	for _, p := range Pads {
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
			known[strings.TrimPrefix(x.ID, "solana_")] = true
		}
		if len(ds) == 0 {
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
	if len(missing) > 0 {
		return fmt.Errorf("CoinGecko does not list these venues: %s", strings.Join(missing, ", "))
	}
	return nil
}

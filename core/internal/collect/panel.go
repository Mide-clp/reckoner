package collect

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mide-clp/half-life/core/internal/cg"
)

// Panel settings.
const (
	panelLoop = "panel"
	// PanelFloor is the pool money a pool needs to be in the panel.
	PanelFloor = 10000
	// PanelStart is when the day's pass may begin (UTC).
	PanelStart = 45 * time.Minute
	// PanelMaxPages bounds one day's pass (405 pages answered on 4 Dec).
	PanelMaxPages = 800
	// panelPerRun is how many pages one run reads, so a pass is spread over
	// a few runs and other loops are never starved.
	panelPerRun = 150
)

// Panel reads the day's panel onward from the last page saved: Solana pools
// with PanelFloor or more, largest first, 20 a page, until a short page.
// A run stopped by a pause or a ceiling goes on from there next time; a
// page is never read twice in a day.
func (d *Deps) Panel(ctx context.Context) error {
	now := d.now()
	day := now.Truncate(24 * time.Hour)
	if now.Sub(day) < PanelStart {
		return nil
	}
	var pages int
	var done bool
	err := d.DB.QueryRow(ctx, `insert into panel_runs (day, floor_usd, started_at, updated_at) values ($1, $2, $3, $3)
		on conflict (day) do update set updated_at = panel_runs.updated_at returning pages, done`, day, PanelFloor, now).Scan(&pages, &done)
	if err != nil || done {
		return err
	}
	c := d.CG.For(panelLoop)
	for i := 0; i < panelPerRun; i++ {
		page := pages + 1
		if page > PanelMaxPages {
			_, err := d.DB.Exec(ctx, `update panel_runs set done = true, updated_at = $2 where day = $1`, day, d.now())
			return err
		}
		q := cg.Sweep{Floor: PanelFloor, Sort: "reserve_in_usd_desc", Page: page}
		r, err := c.Raw(ctx, "/onchain/pools/megafilter", q.Filter().Values())
		if err != nil {
			return err
		}
		ps, err := parsePanel(r.Body)
		if err != nil {
			return fmt.Errorf("panel page %d: %w", page, err)
		}
		at := d.now()
		tx, err := d.DB.Begin(ctx)
		if err != nil {
			return err
		}
		for _, p := range ps {
			if _, err := tx.Exec(ctx, `insert into panel_pools (day, pool, base_mint, dex, name, created_at, read_at, page, reserve_usd, volume_24h,
					price_usd, fdv_usd, market_cap, change_24h, buys_24h, sells_24h, buyers_24h, sellers_24h)
				values ($1, $2, nullif($3, ''), nullif($4, ''), nullif($5, ''), $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)
				on conflict (day, pool) do nothing`,
				day, p.Address, p.BaseMint, p.Dex, p.Name, p.CreatedAt, at, page, p.Reserve, p.Volume, p.Price, p.FDV, p.MCap, p.Change,
				p.Buys, p.Sells, p.Buyers, p.Sellers); err != nil {
				tx.Rollback(ctx)
				return err
			}
		}
		last := len(ps) < cg.PageSize
		if _, err := tx.Exec(ctx, `update panel_runs set pages = $2, done = $3, updated_at = $4 where day = $1`, day, page, last, at); err != nil {
			tx.Rollback(ctx)
			return err
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
		pages = page
		if last {
			return nil
		}
	}
	return nil
}

// PanelPool is one pool of a panel page.
type PanelPool struct {
	Address, BaseMint, Dex, Name string
	CreatedAt                    *time.Time
	Reserve, Volume, Price, FDV  *float64
	MCap, Change                 *float64
	Buys, Sells, Buyers, Sellers *int
}

func parsePanel(b []byte) ([]PanelPool, error) {
	var v struct {
		Data []struct {
			Attributes struct {
				Address   string                     `json:"address"`
				Name      string                     `json:"name"`
				CreatedAt string                     `json:"pool_created_at"`
				Price     json.RawMessage            `json:"base_token_price_usd"`
				Reserve   json.RawMessage            `json:"reserve_in_usd"`
				FDV       json.RawMessage            `json:"fdv_usd"`
				MCap      json.RawMessage            `json:"market_cap_usd"`
				Volume    map[string]json.RawMessage `json:"volume_usd"`
				Change    map[string]json.RawMessage `json:"price_change_percentage"`
				Tx        map[string]struct {
					Buys    *int `json:"buys"`
					Sells   *int `json:"sells"`
					Buyers  *int `json:"buyers"`
					Sellers *int `json:"sellers"`
				} `json:"transactions"`
			} `json:"attributes"`
			Relationships struct {
				Base struct {
					Data struct {
						ID string `json:"id"`
					} `json:"data"`
				} `json:"base_token"`
				Dex struct {
					Data struct {
						ID string `json:"id"`
					} `json:"data"`
				} `json:"dex"`
			} `json:"relationships"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return nil, err
	}
	if v.Data == nil {
		return nil, errors.New("no data list in the answer")
	}
	out := make([]PanelPool, 0, len(v.Data))
	for _, x := range v.Data {
		a := x.Attributes
		if a.Address == "" {
			continue
		}
		p := PanelPool{Address: a.Address, Name: a.Name, BaseMint: strings.TrimPrefix(x.Relationships.Base.Data.ID, "solana_"),
			Dex: x.Relationships.Dex.Data.ID, Price: numOf(a.Price), Reserve: numOf(a.Reserve), FDV: numOf(a.FDV), MCap: numOf(a.MCap),
			Volume: numOf(a.Volume["h24"]), Change: numOf(a.Change["h24"])}
		if t, err := time.Parse(time.RFC3339, a.CreatedAt); err == nil {
			p.CreatedAt = &t
		}
		if t, ok := a.Tx["h24"]; ok {
			p.Buys, p.Sells, p.Buyers, p.Sellers = t.Buys, t.Sells, t.Buyers, t.Sellers
		}
		out = append(out, p)
	}
	return out, nil
}

package collect

import (
	"context"

	"github.com/mide-clp/half-life/core/internal/cg"
)

// MovedBatches is how many calls a run spends on open pools' own creation
// times (50 pools a call).
const MovedBatches = 6

// MovedTimes reads, once for each token that left its curve, when its open
// pool was created and on which venue. A check only notices the move up to
// an hour later; the pool's own time says how long the token took.
func (d *Deps) MovedTimes(ctx context.Context) error {
	rows, err := d.DB.Query(ctx, `select id, current_pool from launches
		where graduated_at is not null and moved_read_at is null order by id limit $1`, MovedBatches*cg.MultiMax)
	if err != nil {
		return err
	}
	ids := map[string][]int64{}
	var pools []string
	for rows.Next() {
		var id int64
		var pool string
		if err := rows.Scan(&id, &pool); err != nil {
			rows.Close()
			return err
		}
		if _, ok := ids[pool]; !ok {
			pools = append(pools, pool)
		}
		ids[pool] = append(ids[pool], id)
	}
	rows.Close()
	c := d.CG.For("reader")
	for i := 0; i < len(pools); i += cg.MultiMax {
		batch := pools[i:min(i+cg.MultiMax, len(pools))]
		got, _, err := c.PoolsMulti(ctx, batch)
		if err != nil {
			if stopping(err) {
				return err
			}
			continue // not answered: read again on a later run
		}
		at := d.now()
		for _, addr := range batch {
			p, ok := got[addr]
			for _, id := range ids[addr] {
				// a pool CoinGecko does not return has no time to give
				if _, err := d.DB.Exec(ctx, `update launches set moved_read_at = $2, moved_at = $3 where id = $1`, id, at, p.CreatedAt); err != nil {
					return err
				}
				if ok && p.Dex != "" {
					if _, err := d.DB.Exec(ctx, `update launch_pools set dex_id = $3 where launch_id = $1 and pool_address = $2 and role = 'graduated'`, id, addr, p.Dex); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

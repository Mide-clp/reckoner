// Package quota counts CoinGecko calls per loop per UTC day and refuses a
// call over the loop's ceiling before it is sent.
//
// Carried from crypto-research-harness core/internal/quota/quota.go (Take,
// Used, Querier); the FMP constants are dropped and the hosts are
// Half-Life's loops (coingecko-sampler, coingecko-reader, ...).
package quota

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// ErrCeiling is returned when a loop has used its day's calls.
var ErrCeiling = errors.New("the loop has used its CoinGecko calls for today")

// Querier is what Take needs: a pool, a connection or a transaction.
type Querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Take counts one call to host for today (UTC) when the day's count is
// under ceiling, and answers whether the call may go ahead and the count
// after it. A database error refuses the call: an uncounted call could
// spend the operator's allowance blind.
func Take(ctx context.Context, q Querier, host string, ceiling int) (bool, int, error) {
	var n int
	err := q.QueryRow(ctx, `insert into api_calls (day, host, calls) values ((now() at time zone 'utc')::date, $1, 1)
		on conflict (day, host) do update set calls = api_calls.calls + 1, updated_at = now()
		where api_calls.calls < $2
		returning calls`, host, ceiling).Scan(&n)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, ceiling, nil
	}
	if err != nil {
		return false, 0, err
	}
	if n > ceiling {
		return false, n, nil
	}
	return true, n, nil
}

// Must is Take as an error: nil to go ahead.
func Must(ctx context.Context, q Querier, host string, ceiling int) error {
	ok, _, err := Take(ctx, q, host, ceiling)
	if err != nil {
		return fmt.Errorf("count the call: %w", err)
	}
	if !ok {
		return fmt.Errorf("%s: %w", host, ErrCeiling)
	}
	return nil
}

// Used is today's count for host (0 when nothing was called).
func Used(ctx context.Context, q Querier, host string) int {
	var n int
	_ = q.QueryRow(ctx, `select coalesce((select calls from api_calls where day = (now() at time zone 'utc')::date and host = $1), 0)`, host).Scan(&n)
	return n
}

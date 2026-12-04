#!/bin/sh
# Read-only export from the research harness's database, by PLAN-v3's
# "Importing from the harness" method: one SELECT per file, as CSV, into
# data/import/harness-2026-12-04/ (gitignored). The session is read-only
# (default_transaction_read_only=on) and runs only \copy (select ...) to stdout.
# It runs from an empty folder, so compose loads none of the harness's files;
# it never opens the harness's secrets/ or backups/.
#
# Exported: crypto themes only (no stock themes), and the graded lists' daily
# scores per source (totals per list, never per-token rows). The DexScreener,
# Jupiter and pump.fun lists may be shown as totals per list with each source
# named (operator, DECISIONS-2026-12-04b); no per-token vendor data is exported.
# Never exported: tg:* sources, meme_signals rows, wallets, the desk's book,
# anything about the operator's trades. AI-written theme drafts are left out.
set -eu
ROOT=$(cd "$(dirname "$0")/.." && pwd)
OUT="$ROOT/data/import/harness-2026-12-04"
mkdir -p "$OUT"
rm -rf "$OUT/private"
EMPTY=$(mktemp -d)
trap 'rmdir "$EMPTY"' EXIT

x() { # x <file> "<select ...>"
  (cd "$EMPTY" && docker compose -p harness exec -T -e PGOPTIONS='-c default_transaction_read_only=on' \
    postgres psql -U harness -d harness -v ON_ERROR_STOP=1 -X -q \
    -c "\\copy ($2) to stdout with (format csv, header true)") > "$OUT/$1.csv"
  echo "$1: $(($(wc -l < "$OUT/$1.csv") - 1)) rows"
}

CRYPTO="select m.coingecko_id from theme_members m join themes t on t.id = m.theme_id where t.market = 'crypto'"

x category_snapshots "select * from category_snapshots"
x market_daily "select * from market_daily"
x themes "select t.id, t.slug, t.name, t.market, t.source, t.category_ids, t.benchmark, t.status, t.status_reason, t.first_detected_at, t.adopted_at, t.status_at, t.score, t.evidence from themes t where t.market = 'crypto'"
x theme_members "select m.* from theme_members m join themes t on t.id = m.theme_id where t.market = 'crypto'"
x theme_member_daily "select d.* from theme_member_daily d where d.coingecko_id in ($CRYPTO)"
x theme_signals "select g.* from theme_signals g join themes t on t.id = g.theme_id where t.market = 'crypto'"
x theme_event "select e.* from theme_event e join themes t on t.id = e.theme_id where t.market = 'crypto'"
x theme_conditions "select p.id, p.thesis_id, p.kind, p.claim, p.spec, p.state, p.last_value, p.first_trip_at, p.last_checked_at, th.subject_id from thesis_predicate p join thesis th on th.id = p.thesis_id join themes t on t.subject_id = th.subject_id where t.market = 'crypto'"
x source_scores "select * from meme.meme_source_scores where source_id like 'feed:gt_%' and basis = 'standard'"
x source_scores_vendor "select * from meme.meme_source_scores where (source_id like 'feed:ds_%' or source_id like 'feed:jup_%' or source_id = 'feed:pumpportal') and basis = 'standard'"

(cd "$OUT" && shasum -a 256 *.csv > SHA256SUMS)
echo "written to $OUT"

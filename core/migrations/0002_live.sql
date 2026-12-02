-- Live collection bookkeeping.
-- info_read_at: when the token's CoinGecko info was read (name, listing,
-- categories); null until it was. buys_read_at: when the early buys were
-- read for F27.
alter table launches add column if not exists info_read_at timestamptz;
alter table launches add column if not exists buys_read_at timestamptz;
create index if not exists launches_info_todo on launches (born_at) where info_read_at is null;

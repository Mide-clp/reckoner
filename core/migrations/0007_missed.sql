-- A pool CoinGecko does not return is asked for again on the next run
-- before it is stored missing (review finding 3): the first miss is kept here.
alter table observations add column if not exists missed_at timestamptz;

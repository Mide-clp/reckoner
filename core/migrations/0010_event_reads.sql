-- Review finding 10: when each pool's liquidity events were read, so a
-- death on a pool not read since is "not read yet", never "faded away";
-- and when each event was fetched, so events are read as of (finding 13).
create table if not exists event_reads (
    pool_address text not null,
    read_at      timestamptz not null,
    resp_hash    text,
    primary key (pool_address, read_at)
);
alter table liquidity_events add column if not exists read_at timestamptz;

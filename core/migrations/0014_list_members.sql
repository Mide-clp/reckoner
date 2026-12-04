-- A1 and A2 (PLAN-v3): who was on each of CoinGecko's lists, with rank, and
-- what happened to each token after its first appearance that day.
create table if not exists list_members (
	snapshot_id bigint not null references list_snapshots (id),
	list        text not null,
	side        text not null default '',  -- gainers or losers on top_gainers_losers
	rank        int not null,
	fetched_at  timestamptz not null,
	kind        text not null,              -- pool (Solana pool address) or coin (CoinGecko coin id)
	member      text not null,
	base_mint   text,
	name        text,
	symbol      text,
	price_usd   numeric,
	reserve_usd numeric,
	volume_24h  numeric,
	primary key (snapshot_id, side, rank)
);
create index if not exists list_members_member on list_members (member, fetched_at);

-- one row per list, UTC day and token: the first time it was seen there
create table if not exists list_appearances (
	id            bigserial primary key,
	list          text not null,
	side          text not null default '',
	day           date not null,
	kind          text not null,
	member        text not null,
	base_mint     text,
	first_seen_at timestamptz not null,
	first_rank    int not null,
	price_usd     numeric,
	reserve_usd   numeric,
	unique (list, side, day, member)
);

-- readings 1, 6 and 24 hours after a first appearance
create table if not exists followups (
	appearance_id bigint not null references list_appearances (id),
	horizon       text not null,
	due_at        timestamptz not null,
	status        text not null default 'due',  -- due, ok, late, missing
	observed_at   timestamptz,
	price_usd     numeric,
	reserve_usd   numeric,
	volume_24h    numeric,
	swaps_24h     int,
	market_cap    numeric,
	resp_hash     text,
	primary key (appearance_id, horizon)
);
create index if not exists followups_due on followups (status, due_at);

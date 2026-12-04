-- The daily panel (PLAN-v3): every Solana pool holding $25,000 or more,
-- once a UTC day. Pool money cannot be read for a past day, so a day not
-- collected is lost. The comparison group (A3) and the Solana view of
-- narratives (A9) draw on it.
create table if not exists panel_runs (
	day        date primary key,
	floor_usd  numeric not null,
	pages      int not null default 0,   -- pages read so far
	done       boolean not null default false,
	started_at timestamptz not null,
	updated_at timestamptz not null
);
create table if not exists panel_pools (
	day          date not null,
	pool         text not null,
	base_mint    text,
	dex          text,
	name         text,
	created_at   timestamptz,
	read_at      timestamptz not null,
	page         int not null,
	reserve_usd  numeric,
	volume_24h   numeric,
	price_usd    numeric,
	fdv_usd      numeric,
	market_cap   numeric,
	change_24h   numeric,
	buys_24h     int,
	sells_24h    int,
	buyers_24h   int,
	sellers_24h  int,
	primary key (day, pool)
);

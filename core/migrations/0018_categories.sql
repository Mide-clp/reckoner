-- Narratives' daily reads (PLAN-v3, "must start collecting today"): CoinGecko's
-- category totals and the market, and the onchain categories with their
-- Solana pools. None can be read for a past day, so each answer is kept
-- whole as well as by row. Read once a day; a read is never repeated in a day.
create table if not exists category_reads (
	day        date not null,
	source     text not null,           -- coins_categories, global, onchain_categories, onchain_category_pools
	key        text not null default '', -- page number, or the onchain category id
	fetched_at timestamptz not null,
	status     int not null,
	body       jsonb,
	resp_hash  text,
	primary key (day, source, key)
);

create table if not exists category_totals (
	day         date not null,
	category_id text not null,
	name        text,
	market_cap  numeric,
	change_24h  numeric,
	volume_24h  numeric,
	top_3       text[],
	updated_at  timestamptz,
	primary key (day, category_id)
);

create table if not exists onchain_categories (
	day           date not null,
	category_id   text not null,
	name          text,
	page          int not null,
	reserve_usd   numeric,
	fdv_usd       numeric,
	volume_24h    numeric,
	tx_24h        bigint,
	volume_change jsonb,
	primary key (day, category_id)
);

create table if not exists onchain_category_pools (
	day         date not null,
	category_id text not null,
	rank        int not null,
	pool        text not null,
	base_mint   text,
	name        text,
	price_usd   numeric,
	reserve_usd numeric,
	volume_24h  numeric,
	primary key (day, category_id, pool)
);

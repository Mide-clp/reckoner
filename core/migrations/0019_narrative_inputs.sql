-- Narratives (PLAN-v3.1): the categories screened on the first day, who
-- was in each of them on each day (CoinGecko answers for now only, so a
-- day not frozen is lost), and each member coin's daily history, read once,
-- for the detector's baselines.
create table if not exists narrative_screen (
	category_id text primary key,
	name        text not null,
	rank        int not null,        -- 1 is the largest by market value on picked_on
	market_cap  numeric,
	members     int not null,        -- members CoinGecko returned on picked_on (at most 25)
	picked_on   date not null
);

-- categories passed over while the screen was picked, and why
create table if not exists narrative_screen_skips (
	category_id text primary key,
	name        text,
	market_cap  numeric,
	reason      text not null,
	picked_on   date not null
);

-- each screened category's largest members, as read that UTC day
create table if not exists category_members (
	day          date not null,
	category_id  text not null,
	rank         int not null,
	coin_id      text not null,
	symbol       text,
	name         text,
	price_usd    numeric,
	market_cap   numeric,
	volume_24h   numeric,
	change_7d    numeric,
	change_30d   numeric,
	ath_usd      numeric,
	last_updated timestamptz,
	fetched_at   timestamptz not null,
	resp_hash    text,
	primary key (day, category_id, rank)
);
create index if not exists category_members_coin on category_members (coin_id, day);

-- one history read per coin (and '_global' for the whole market)
create table if not exists coin_history_reads (
	coin_id    text primary key,
	fetched_at timestamptz not null,
	status     int not null,
	points     int not null default 0,
	first_day  date,
	last_day   date,
	resp_hash  text
);

-- one point a coin a UTC day: CoinGecko's midnight point from the history
-- read, or the day's markets read; '_global' is the whole market
create table if not exists coin_days (
	coin_id    text not null,
	day        date not null,
	price_usd  numeric,
	market_cap numeric,
	volume     numeric,
	source     text not null,       -- history or markets
	primary key (coin_id, day)
);

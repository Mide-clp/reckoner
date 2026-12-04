-- A3 (PLAN-v3.1): the comparison group. For each followed pool's first
-- appearance on a list, one pool drawn at random, within the hour, from the
-- daily panel: of similar age and pool money, on no list that day. It is
-- followed at 1, 6 and 24 hours like the listed one.
alter table list_appearances add column if not exists pool_created_at timestamptz;

create table if not exists controls (
	appearance_id   bigint primary key references list_appearances (id),
	status          text not null,        -- drawn, no_match (no similar pool in the panel), missed (not drawn within the hour)
	drawn_at        timestamptz not null,
	panel_day       date,
	candidates      int not null default 0,
	pool            text,
	pool_created_at timestamptz,
	price_usd       numeric,               -- at the draw
	reserve_usd     numeric,
	resp_hash       text
);

create table if not exists control_followups (
	appearance_id bigint not null references controls (appearance_id),
	horizon       text not null,
	due_at        timestamptz not null,
	status        text not null default 'due',
	observed_at   timestamptz,
	price_usd     numeric,
	reserve_usd   numeric,
	volume_24h    numeric,
	swaps_24h     int,
	market_cap    numeric,
	resp_hash     text,
	primary key (appearance_id, horizon)
);
create index if not exists control_followups_due on control_followups (status, due_at);

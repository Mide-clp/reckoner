-- A6, A7 (PLAN-v3.1): each day's detector run, every screened category's
-- numbers and stage, the calls with their members as frozen that day and
-- their conditions, the daily checks of those conditions and the stage
-- moves. A call is written before its outcome; the day's record goes to
-- Solana that night.
create table if not exists narrative_runs (
	day        date primary key,
	ran_at     timestamptz not null,
	categories int not null,
	placed     int not null,
	calls      int not null,
	note       text
);
create table if not exists narrative_measures (
	day         date not null,
	category_id text not null,
	stage       text,
	measures    jsonb not null,
	primary key (day, category_id)
);
create table if not exists narrative_calls (
	id          bigserial primary key,
	category_id text not null,
	name        text not null,
	day         date not null,          -- the day of the call
	made_at     timestamptz not null,
	stage       text not null,          -- the stage called
	current     text not null,          -- the stage now
	leader      text,
	measures    jsonb not null,
	unique (category_id, day)
);
create table if not exists narrative_call_members (
	call_id    bigint not null references narrative_calls (id),
	rank       int not null,
	coin_id    text not null,
	price_usd  numeric,
	market_cap numeric,
	primary key (call_id, rank)
);
create table if not exists narrative_call_conditions (
	call_id   bigint not null references narrative_calls (id),
	key       text not null,
	op        text not null,
	threshold numeric not null,
	at_call   numeric not null,
	primary key (call_id, key)
);
create table if not exists narrative_checks (
	call_id bigint not null references narrative_calls (id),
	day     date not null,
	key     text not null,
	value   numeric,
	read    boolean not null,
	holds   boolean not null,
	primary key (call_id, day, key)
);
create table if not exists narrative_stages (
	call_id   bigint not null references narrative_calls (id),
	day       date not null,
	from_stage text not null,
	to_stage   text not null,
	broken    int not null,
	primary key (call_id, day)
);

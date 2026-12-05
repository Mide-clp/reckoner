-- CoinGecko's own lists (trending pools, new pools, trending searches, top
-- gainers and losers), saved as they were shown, with the time they were
-- read. They cannot be fetched for a past time, so each snapshot is kept
-- whole.
create table if not exists list_snapshots (
	id         bigserial primary key,
	list       text not null,
	params     text not null default '',
	fetched_at timestamptz not null,
	status     int not null,
	items      int,
	body       jsonb,
	resp_hash  text
);
create index if not exists list_snapshots_list_at on list_snapshots (list, fetched_at);

-- Coordinator, 5 Dec: a narrative's coins measure the story, not cash parked
-- in it. A coin in a stablecoin, wrapped, bridged or liquid-staking group on
-- CoinGecko, or one that moved less than 5% in 30 days, is left out of every
-- narrative's frozen coins. Decided once a UTC day, with the reason kept.
create table if not exists coins_left_out (
	day     date not null,
	coin_id text not null,
	reason  text not null,
	primary key (day, coin_id)
);
-- the day's list is complete: the detector waits for this row
create table if not exists coins_left_out_days (
	day    date primary key,
	groups int not null,
	at     timestamptz not null
);

-- Lists (PLAN-v3.1): which CoinGecko coins live on Solana, read once a UTC
-- day from /coins/list?include_platform=true, so trending coins and top
-- gainers and losers can be counted for Solana ones only.
create table if not exists coin_platforms (
	day         date not null,
	coin_id     text not null,
	solana_mint text not null,
	primary key (day, coin_id)
);
create table if not exists coin_platform_reads (
	day        date primary key,
	fetched_at timestamptz not null,
	coins      int not null,
	solana     int not null,
	resp_hash  text
);

-- GeckoTerminal's category pools have no network filter. It ignores
-- network=solana and sends the busiest pools of every network. About a third
-- are not on Solana. Each pool's network is kept. Rows already read get the
-- network from the base token. Solana mints have no prefix; mints on other
-- networks keep their prefix.
alter table onchain_category_pools add column if not exists network text;
update onchain_category_pools set network = case when position('_' in base_mint) > 0 then split_part(base_mint, '_', 1) else 'solana' end
	where network is null and base_mint is not null;

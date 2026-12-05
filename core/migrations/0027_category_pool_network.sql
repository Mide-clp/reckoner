-- GeckoTerminal's category pools have no network filter: network=solana is
-- ignored and the busiest pools of every network come back (about a third
-- were not Solana on 4 and 5 Dec). Each pool's network is kept, and the
-- days already read are filled from the base token (Solana mints are kept
-- without their prefix, every other network's keep it).
alter table onchain_category_pools add column if not exists network text;
update onchain_category_pools set network = case when position('_' in base_mint) > 0 then split_part(base_mint, '_', 1) else 'solana' end
	where network is null and base_mint is not null;

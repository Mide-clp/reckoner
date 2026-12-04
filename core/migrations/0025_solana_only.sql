-- Trending search pools cover every network; only Solana pools are
-- followed. Appearances of other networks' pools (their addresses start 0x)
-- are no longer followed and their readings not yet taken are dropped.
update list_appearances set followed = false where kind = 'pool' and member like '0x%';
delete from followups f using list_appearances a where f.appearance_id = a.id and not a.followed and f.status = 'due';

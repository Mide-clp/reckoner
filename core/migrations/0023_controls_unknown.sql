-- A3: a draw with nothing to match on (no pool money or creation time from
-- the list) is 'unknown', not 'no_match'. The first draws, before creation
-- times were kept, are marked so.
update controls c set status = 'unknown' from list_appearances a
	where c.appearance_id = a.id and c.status = 'no_match' and (a.pool_created_at is null or a.reserve_usd is null);

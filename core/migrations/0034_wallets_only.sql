-- The first chain reads counted a pool's own token account as a wallet on
-- launchpads whose pools are held by an address with no account. Those
-- shares are dropped, and launches still young enough are read again.
delete from birth_checks where source = 'rpc' and check_id in ('top10_concentration', 'dev_held_share');
update launches set chain_read_at = null where chain_read_at is not null;

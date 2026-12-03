-- Review finding 7: token info is read again at 7 days for launches still
-- alive. Listing and sectors carry when they were read, so a table read as
-- of a time sees only what was known then (finding 13).
alter table launches add column if not exists listed_at timestamptz;
alter table launches add column if not exists revisit_read_at timestamptz;
alter table launch_sectors add column if not exists read_at timestamptz;
update launches set listed_at = coalesce(info_read_at, first_seen_at) where coingecko_coin_id is not null and listed_at is null;
update launch_sectors s set read_at = coalesce(l.info_read_at, l.first_seen_at) from launches l where l.id = s.launch_id and s.read_at is null;
create index if not exists launches_revisit_todo on launches (born_at) where revisit_read_at is null;

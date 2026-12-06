-- When Half-Life began to read every launch: the start of the first half hour
-- read whole on every venue. Launches before it are part of each hour.
alter table collect_state add column if not exists full_read_from timestamptz;

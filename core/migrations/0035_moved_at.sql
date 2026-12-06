-- When a token's open pool was itself created, read from the pool's own
-- answer: graduated_at is only when a check first noticed the move.
alter table launches add column if not exists moved_at timestamptz;
alter table launches add column if not exists moved_read_at timestamptz;
create index if not exists launches_moved_unread on launches (id) where graduated_at is not null and moved_read_at is null;

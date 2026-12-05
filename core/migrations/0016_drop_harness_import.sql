-- The app holds only what it read itself: the rows imported on 4 December
-- are dropped.
drop schema if exists harness_import cascade;
drop table if exists imports;

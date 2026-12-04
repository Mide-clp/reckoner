-- No harness data in the app (operator, DECISIONS-2026-12-04b, last
-- section): the rows imported on 4 December are dropped.
drop schema if exists harness_import cascade;
drop table if exists imports;

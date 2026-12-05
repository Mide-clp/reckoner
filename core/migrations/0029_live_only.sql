-- Live data only: the table that said which made-up set a database was
-- loaded from goes, and the launchpads' read slots get a plain name.
drop table if exists recording;
alter table if exists sample_slots rename to read_slots;

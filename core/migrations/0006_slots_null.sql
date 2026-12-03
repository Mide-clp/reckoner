-- Recordings made before 0005 have no slot_minutes; the loader writes null
-- for a missing column, so the column takes null and readers assume 60.
alter table sample_slots alter column slot_minutes drop not null;

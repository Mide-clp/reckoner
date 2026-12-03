-- The sampler's slot became half an hour (review finding 2, 3 Dec 2026),
-- so every launch is stored before its 1-hour reading's window opens.
-- Earlier rows (and recordings) are hour slots.
alter table sample_slots add column if not exists slot_minutes int not null default 60;

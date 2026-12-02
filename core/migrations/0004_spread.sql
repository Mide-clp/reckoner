-- The sampler reads a busy hour at pages spread across it and estimates the
-- hour's pools from the pages' times (3 Dec 2026: pump.fun makes about
-- 2,400 pools an hour, 20 to a page).
alter table sample_slots add column if not exists pools_estimated int;

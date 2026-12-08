-- The sampler reads pages spread across a busy hour. It estimates the hour's
-- pools from the pages' times. For example, pump.fun makes about 2,400
-- pools an hour, 20 to a page.
alter table sample_slots add column if not exists pools_estimated int;

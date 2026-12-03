-- Review finding 13: when each early buy was read, so buys are read as of.
-- Buyer figures are not part of an edition: buys are deleted after 45 days
-- or when their wallet's owner asks, which must not change an edition.
alter table early_buys add column if not exists read_at timestamptz;

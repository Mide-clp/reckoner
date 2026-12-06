-- Every launch is read once from Solana: who made it and when it was read.
-- Holder counts come later, for tokens still trading at 1 hour.
alter table launches add column if not exists creator text;
alter table launches add column if not exists chain_read_at timestamptz;
alter table launches add column if not exists holders integer;
alter table launches add column if not exists holders_top10 numeric;
alter table launches add column if not exists holders_read_at timestamptz;
create index if not exists launches_creator on launches (creator) where creator is not null;
create index if not exists launches_chain_unread on launches (born_at) where chain_read_at is null;

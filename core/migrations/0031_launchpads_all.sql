-- Every launchpad, not five picked on 3 December: venues found in
-- CoinGecko's daily list of Solana venues, and launchpads built on a shared
-- venue told apart on Solana by each pool's config or platform account.
alter table launchpads add column if not exists venue text;
alter table launchpads add column if not exists chain_keys text[] default '{}';
alter table launchpads add column if not exists origin text default 'configured';
alter table launchpads add column if not exists added_at timestamptz;
alter table launchpads add column if not exists active boolean default true;
alter table launchpads add column if not exists pools_day int;
update launchpads set venue = dex_ids[1] where venue is null;

-- every Solana venue CoinGecko lists, and whether it is a launchpad
create table if not exists venues_seen (
    dex_id     text primary key,
    name       text not null,
    first_seen timestamptz not null,
    launchpad  boolean not null,
    why        text not null
);

-- the config (Meteora DBC) or platform (LaunchLab) account of each pool
-- read on a shared venue; key is null when the account could not be read
create table if not exists pool_keys (
    pool_address text primary key,
    venue        text not null,
    key          text,
    read_at      timestamptz not null
);
create index if not exists pool_keys_venue_key on pool_keys (venue, key);

-- what a key's own account says about it (LaunchLab platforms carry a name
-- and a website on Solana)
create table if not exists chain_names (
    venue   text not null,
    key     text not null,
    name    text,
    web     text,
    read_at timestamptz not null,
    primary key (venue, key)
);

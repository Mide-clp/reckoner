-- Half-Life's schema. Runs on an empty database. Half-Life does not apply
-- platform/migrations (they assume the research core's tables); it creates
-- loop_runs and api_calls itself, in the shape platform/go/loops and the
-- harness quota package read and write.

-- Housekeeping ------------------------------------------------------------

create table if not exists loop_runs (
    name          text primary key,
    last_started  timestamptz,
    last_finished timestamptz,
    last_ok       boolean,
    last_error    text,
    runs          bigint not null default 0,
    updated_at    timestamptz not null default now()
);

create table if not exists api_calls (
    day        date not null,
    host       text not null,
    calls      int  not null default 0,
    updated_at timestamptz not null default now(),
    primary key (day, host)
);

create table if not exists responses (
    hash       text primary key,
    url        text not null,
    fetched_at timestamptz not null,
    bytes      int not null,
    kept       boolean not null default false
);

-- Population --------------------------------------------------------------

create table if not exists launchpads (
    id           text primary key,
    name         text not null,
    dex_ids      text[] not null default '{}',
    category_ids text[] not null default '{}',
    separable    boolean not null default true,
    note         text not null default '',
    read_at      timestamptz,
    resp_hash    text
);

create table if not exists sample_slots (
    launchpad_id    text not null,
    slot_start      timestamptz not null,
    source          text not null,
    pages_read      int not null default 0,
    pools_taken     int not null default 0,
    read_to_end     boolean not null default false,
    oldest_taken_at timestamptz,
    resp_hashes     text[] not null default '{}',
    read_at         timestamptz not null default now(),
    primary key (launchpad_id, slot_start, source)
);

create table if not exists launches (
    id                bigserial primary key,
    base_mint         text not null unique,
    launchpad_id      text not null,
    first_pool        text not null,
    current_pool      text not null,
    born_at           timestamptz not null,
    slot_start        timestamptz not null,
    source            text not null default 'sampler',
    graduated_at      timestamptz,
    coingecko_coin_id text,
    name              text not null default '',
    symbol            text not null default '',
    first_seen_at     timestamptz not null default now(),
    birth_resp_hash   text
);
create index if not exists launches_pad_born on launches (launchpad_id, born_at);

create table if not exists launch_pools (
    launch_id    bigint not null references launches (id) on delete cascade,
    pool_address text not null,
    dex_id       text not null,
    role         text not null,
    created_at   timestamptz not null,
    primary key (launch_id, pool_address)
);
create index if not exists launch_pools_addr on launch_pools (pool_address);

-- Readings ----------------------------------------------------------------

create table if not exists observations (
    launch_id      bigint not null references launches (id) on delete cascade,
    age            text not null,
    due_at         timestamptz not null,
    observed_at    timestamptz,
    pool_address   text not null,
    price_usd      numeric,
    reserve_usd    numeric,
    reserve_sol    numeric,
    volume_24h_usd numeric,
    swaps_24h      int,
    graduated      boolean not null default false,
    status         text not null default 'due',
    resp_hash      text,
    primary key (launch_id, age)
);
create index if not exists observations_due on observations (status, due_at);

create table if not exists pool_daily (
    pool_address text not null,
    day          date not null,
    volume_usd   numeric,
    close_usd    numeric,
    resp_hash    text,
    primary key (pool_address, day)
);

create table if not exists sol_price_daily (
    day       date primary key,
    usd       numeric not null,
    resp_hash text
);

create table if not exists birth_checks (
    launch_id bigint not null references launches (id) on delete cascade,
    check_id  text not null,
    outcome   text not null,
    reason    text,
    value     numeric,
    threshold numeric,
    claim     text not null default '',
    source    text not null,
    read_at   timestamptz not null,
    resp_hash text,
    primary key (launch_id, check_id)
);

create table if not exists launch_sectors (
    launch_id bigint not null references launches (id) on delete cascade,
    sector_id text not null,
    primary key (launch_id, sector_id)
);

create table if not exists early_buys (
    launch_id    bigint not null references launches (id) on delete cascade,
    wallet       text not null,
    tx_signature text not null,
    usd          numeric,
    at           timestamptz not null,
    resp_hash    text,
    primary key (launch_id, tx_signature)
);

create table if not exists liquidity_events (
    pool_address text not null,
    tx_signature text not null,
    kind         text not null,
    usd          numeric not null,
    at           timestamptz not null,
    resp_hash    text,
    primary key (pool_address, tx_signature, kind)
);

create table if not exists deaths (
    launch_id    bigint not null references launches (id) on delete cascade,
    floor        text not null,
    age          text not null,
    cause        text not null,
    tx_signature text,
    decided_at   timestamptz not null,
    primary key (launch_id, floor)
);

-- Context -----------------------------------------------------------------

create table if not exists category_snapshots (
    day         date not null,
    category_id text not null,
    name        text not null,
    market_cap  numeric,
    volume_24h  numeric,
    taken_at    timestamptz not null,
    resp_hash   text,
    primary key (day, category_id)
);

create table if not exists sectors (
    id                   text primary key,
    name                 text not null,
    category_ids         text[] not null default '{}',
    onchain_category_ids text[] not null default '{}'
);

create table if not exists market_mood (
    day           date primary key,
    fear_greed    int,
    sol_usd       numeric,
    sol_change_7d numeric,
    new_pools     int,
    resp_hashes   text[] not null default '{}'
);

create table if not exists collect_state (
    id        boolean primary key default true check (id),
    paused    boolean not null default false,
    paused_at timestamptz,
    paused_by text
);
insert into collect_state (id, paused) values (true, false) on conflict do nothing;

-- Published ---------------------------------------------------------------

create table if not exists life_tables (
    id              bigserial primary key,
    launchpad_id    text not null,
    cohort_from     timestamptz not null,
    cohort_to       timestamptz not null,
    definition      text not null,
    split           text,
    rows            jsonb not null,
    half_life_hours numeric,
    n               int not null,
    runners         int,
    sampled_share   numeric,
    computed_at     timestamptz not null,
    input_hash      text not null
);
create index if not exists life_tables_lookup on life_tables (launchpad_id, definition, cohort_from);

create table if not exists funnels (
    launchpad_id text not null,
    cohort_from  timestamptz not null,
    cohort_to    timestamptz not null,
    launched     int not null,
    graduated    int not null,
    liquid_7d    int not null,
    listed       int not null,
    computed_at  timestamptz not null,
    primary key (launchpad_id, cohort_from, cohort_to)
);

create table if not exists figures (
    id          text primary key,
    value       numeric,
    lo          numeric,
    hi          numeric,
    unit        text not null,
    n           int,
    reason      text,
    sentence    text,
    source      text not null,
    as_of       timestamptz not null,
    table_id    bigint,
    resp_hashes text[] not null default '{}',
    detail      jsonb not null default '{}'
);

create table if not exists buyers (
    wallet      text primary key,
    early_buys  int not null,
    alive_7d    int not null,
    share       numeric not null,
    lo          numeric not null,
    hi          numeric not null,
    launchpads  text[] not null default '{}',
    last_seen   timestamptz not null,
    computed_at timestamptz not null
);

create table if not exists editions (
    id              serial primary key,
    week_of         date not null unique,
    frozen_at       timestamptz not null,
    as_of           timestamptz not null,
    method_version  int not null,
    dataset_path    text not null,
    dataset_sha256  text not null,
    note            text not null,
    figure_ids      text[] not null default '{}',
    publisher       text,
    memo_signature  text,
    memo_slot       bigint,
    memo_block_time timestamptz,
    memo_status     text not null default 'unsigned'
);

create table if not exists edition_files (
    edition_id int not null references editions (id) on delete cascade,
    name       text not null,
    rows       int,
    bytes      int not null,
    sha256     text not null,
    primary key (edition_id, name)
);

-- Replay bookkeeping: which recording set the database was loaded from.
create table if not exists recording (
    id          boolean primary key default true check (id),
    kind        text not null,
    recorded_on date not null,
    loaded_at   timestamptz not null default now(),
    set_hash    text not null
);

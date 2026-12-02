-- Accounts exist only for what is a reader's own (PRODUCT-PRINCIPLES.md):
-- sign in with a Solana wallet, follow launchpads, see, publish or delete
-- your own early-buy record. Only the session cookie's SHA-256 is stored.
create table if not exists auth_nonces (
    nonce      text primary key,
    created_at timestamptz not null,
    expires_at timestamptz not null,
    used_at    timestamptz
);
create table if not exists wallet_sessions (
    token_hash bytea primary key,
    wallet     text not null,
    created_at timestamptz not null,
    expires_at timestamptz not null,
    last_seen  timestamptz not null
);
create index if not exists wallet_sessions_wallet on wallet_sessions (wallet);
create table if not exists wallet_prefs (
    wallet       text primary key,
    buyer_public boolean not null default false,
    updated_at   timestamptz not null
);
-- wallets whose owner deleted their data: never collected again
create table if not exists do_not_collect (
    wallet text primary key,
    at     timestamptz not null
);
create table if not exists follows (
    wallet       text not null,
    launchpad_id text not null,
    created_at   timestamptz not null,
    primary key (wallet, launchpad_id)
);

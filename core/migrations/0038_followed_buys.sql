-- The buys of wallets readers follow, read a few times a day so a reader
-- sees what a followed wallet bought and whether the token was on a list
-- that day. Only buys are kept (the token got, when, what it cost), never
-- balances. Rows go after 45 days, and as soon as no reader follows the
-- wallet.
create table if not exists followed_buys (
  wallet text not null,
  mint text not null,
  pool text not null default '',
  at timestamptz not null,
  usd numeric,
  read_at timestamptz not null,
  primary key (wallet, mint, pool, at)
);
create index if not exists followed_buys_at on followed_buys (at);

-- when each followed wallet was last read
create table if not exists followed_reads (
  wallet text primary key,
  read_at timestamptz not null
);

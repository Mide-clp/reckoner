-- What a signed-in reader follows: up to 10 wallets, and any launchpads and
-- narratives. Held under the reader's own wallet, shown only to them, and
-- removed with the rest of their data.
create table if not exists following (
  wallet text not null,
  kind text not null check (kind in ('wallet', 'launchpad', 'narrative')),
  target text not null,
  created_at timestamptz not null,
  primary key (wallet, kind, target)
);
-- When the reader last opened their "since your last visit" panel, and the
-- visit before it, which is what the panel counts from.
create table if not exists reader_visits (
  wallet text primary key,
  seen_at timestamptz not null,
  before_at timestamptz
);

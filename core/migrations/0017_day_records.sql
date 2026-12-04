-- The daily record (PLAN-v3, A5): for each UTC day, the SHA-256 of the day's
-- list memberships as frozen in a file, and its memo on Solana.
create table if not exists day_records (
  kind            text not null,
  day             date not null,
  sha256          text not null,
  items           integer not null,
  file            text not null,
  made_at         timestamptz not null,
  memo_status     text not null default 'unsigned'
                  check (memo_status in ('unsigned', 'sending', 'sent', 'confirmed', 'failed')),
  publisher       text,
  memo_signature  text,
  memo_last_valid bigint,
  memo_slot       bigint,
  memo_block_time timestamptz,
  primary key (kind, day)
);

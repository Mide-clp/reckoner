-- A signed-in reader's own note on a share card: saved once, named in the
-- share link by its id, drawn in quotes as the reader's words. Removed with
-- the rest of the reader's data.
create table if not exists card_notes (
  id text primary key,
  wallet text not null,
  kind text not null,
  target text not null,
  note text not null,
  created_at timestamptz not null
);
create index if not exists card_notes_wallet on card_notes (wallet);

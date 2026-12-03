-- A sent memo keeps its blockhash's last valid height, so a memo whose
-- outcome was not seen (crash, cancelled wait, RPC error) can be settled
-- later: landed, or dropped and sent again (review finding 6).
alter table editions add column if not exists memo_last_valid bigint;

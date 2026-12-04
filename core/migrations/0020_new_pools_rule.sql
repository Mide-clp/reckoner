-- A2 (PLAN-v3.1): about 500 of the day's new pools are followed, chosen by
-- a fixed rule anyone can recompute: the first byte of the SHA-256 of the
-- pool's address is under 71 (71 in 256, about 28% of the roughly 1,800
-- new pools seen a day). Every other list's tokens are all followed.
alter table list_appearances add column if not exists followed boolean not null default true;
update list_appearances set followed = get_byte(sha256(convert_to(member, 'UTF8')), 0) < 71 where list = 'new_pools';
-- readings not yet taken for pools the rule leaves out are not taken
delete from followups f using list_appearances a where f.appearance_id = a.id and not a.followed and f.status = 'due';

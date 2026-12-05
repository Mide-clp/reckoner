-- An edition over a chosen run of days (the first one: 4 to 10 December
-- 2026): week_of is its first day and week_to its last. Weekly editions
-- leave week_to empty. A range edition holds Lists and Narratives only.
alter table editions add column if not exists week_to date;

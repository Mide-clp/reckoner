-- A8 (PLAN-v3.1): each named narrative's result 7 and 30 days after it was
-- named, from its coins as frozen that day, against Bitcoin.
create table if not exists narrative_outcomes (
	call_id     bigint not null references narrative_calls (id),
	days        int not null,
	computed_at timestamptz not null,
	outcome     jsonb not null,
	primary key (call_id, days)
);

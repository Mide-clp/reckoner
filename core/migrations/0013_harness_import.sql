-- Data the research harness made before the hackathon, imported read-only
-- from CSV files (PLAN-v3, "Importing from the harness"). Each file loads
-- into its own table in schema harness_import, every column as text, and
-- is recorded here with its SHA-256 and its label. Nothing here is the
-- app's own work, and no feature may count it as such without the label.
create schema if not exists harness_import;
create table if not exists imports (
	file        text primary key,
	sha256      text not null,
	rows        int not null,
	tbl         text not null,
	private     boolean not null default false,
	label       text not null,
	imported_at timestamptz not null default now()
);

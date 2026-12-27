-- +goose Up
create table drafts (
    project_id uuid not null references projects on delete cascade,
    thread_id uuid references threads on delete cascade,
    body text not null,
    revision bigint not null default 1,
    updated_at timestamptz not null default now(),
    unique nulls not distinct (project_id, thread_id)
);

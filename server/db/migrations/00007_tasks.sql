-- +goose Up
create table tasks (
    id uuid primary key default gen_random_uuid(),
    project_id uuid not null references projects on delete cascade,
    name text not null,
    instructions text not null,
    trigger text not null,
    occurs text not null,
    schedule text,
    minutes integer,
    connector text,
    account_id uuid references accounts on delete cascade,
    events text[] not null default '{}',
    tool text,
    inputs jsonb,
    result text,
    approved boolean not null default true,
    paused boolean not null default false,
    next_at timestamptz,
    last_at timestamptz,
    created_at timestamptz not null default now()
);

create index on tasks (project_id);
create index on tasks (next_at) where next_at is not null;

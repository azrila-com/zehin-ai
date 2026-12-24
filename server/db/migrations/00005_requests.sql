-- +goose Up
create table requests (
    id uuid primary key default gen_random_uuid(),
    seq bigint not null default nextval('timeline'),
    project_id uuid not null references projects on delete cascade,
    thread_id uuid references threads on delete cascade,
    step_id uuid references steps on delete set null,
    kind text not null,
    title text not null,
    payload jsonb not null default '{}',
    state text not null default 'open',
    decision jsonb,
    outcome text,
    unchecked boolean not null default false,
    acts_at timestamptz,
    created_at timestamptz not null default now()
);

create index on requests (project_id, seq);
create index on requests (state) where state in ('open', 'chosen');

create table allowlist (
    project_id uuid not null references projects on delete cascade,
    connector text not null,
    tool text not null,
    created_at timestamptz not null default now(),
    primary key (project_id, connector, tool)
);

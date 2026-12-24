-- +goose Up
create table instructions (
    id uuid primary key default gen_random_uuid(),
    project_id uuid not null references projects on delete cascade,
    body text not null,
    created_at timestamptz not null default now()
);

create table memories (
    id uuid primary key default gen_random_uuid(),
    project_id uuid not null references projects on delete cascade,
    body text not null,
    created_at timestamptz not null default now()
);

create table notes (
    id uuid primary key default gen_random_uuid(),
    seq bigint not null default nextval('timeline'),
    project_id uuid not null references projects on delete cascade,
    kind text not null,
    body text not null,
    created_at timestamptz not null default now()
);

create table files (
    id uuid primary key,
    project_id uuid not null references projects on delete cascade,
    parent_id uuid references files on delete cascade,
    folder boolean not null default false,
    name text not null,
    size bigint not null default 0,
    media_type text not null default '',
    message_id uuid,
    thread_id uuid references threads on delete set null,
    created_at timestamptz not null default now()
);

create index on files (project_id);
create index on files (message_id);

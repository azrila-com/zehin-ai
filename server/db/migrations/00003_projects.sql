-- +goose Up
create sequence timeline;

create table projects (
    id uuid primary key default gen_random_uuid(),
    name text not null,
    coordinator_combination uuid not null references combinations,
    thread_combination uuid references combinations,
    goal text not null default '',
    claude_session text,
    codex_session text,
    last_provider text,
    archived_at timestamptz,
    restoring boolean not null default false,
    notify_requests boolean not null default true,
    notify_problems boolean not null default true,
    notify_resolved boolean not null default false,
    network text not null default 'limited',
    domains text[] not null default '{}',
    variables text not null default '',
    setup text not null default '',
    rebuilds integer not null default 0,
    cache text not null default '',
    created_at timestamptz not null default now()
);

create table threads (
    id uuid primary key default gen_random_uuid(),
    seq bigint not null default nextval('timeline'),
    project_id uuid not null references projects on delete cascade,
    name text not null,
    assignment text not null,
    combination uuid references combinations,
    environment boolean not null default false,
    waiting_on text,
    waiting_until timestamptz,
    repositories jsonb not null default '[]',
    branch text not null default '',
    secret text not null default '',
    claude_session text,
    codex_session text,
    last_provider text,
    resolved_at timestamptz,
    created_at timestamptz not null default now()
);

create table steps (
    id uuid primary key default gen_random_uuid(),
    seq bigint not null default nextval('timeline'),
    project_id uuid not null references projects on delete cascade,
    thread_id uuid references threads on delete cascade,
    provider text not null,
    model text not null,
    effort text not null,
    state text not null default 'running',
    summary text not null default '',
    output text not null default '',
    log jsonb not null default '[]',
    error text,
    context text not null default '',
    attempt integer not null default 1,
    started_at timestamptz not null default now(),
    ended_at timestamptz
);

create table messages (
    id uuid primary key,
    seq bigint not null default nextval('timeline'),
    project_id uuid not null references projects on delete cascade,
    thread_id uuid references threads on delete cascade,
    author text not null,
    body text not null,
    reply_to uuid references messages on delete set null,
    quotes jsonb not null default '[]',
    mentions jsonb not null default '[]',
    step_id uuid references steps on delete set null,
    created_at timestamptz not null default now()
);

create table notices (
    id uuid primary key default gen_random_uuid(),
    seq bigint not null default nextval('timeline'),
    project_id uuid not null references projects on delete cascade,
    thread_id uuid references threads on delete cascade,
    body text not null,
    step_id uuid references steps on delete set null,
    created_at timestamptz not null default now()
);

create unique index one_running_step on steps (project_id, coalesce(thread_id, '00000000-0000-0000-0000-000000000000'))
    where state = 'running';

create index on messages (project_id, seq);
create index on steps (project_id, seq);
create index on threads (project_id, seq);
create index on notices (project_id, seq) where step_id is null;

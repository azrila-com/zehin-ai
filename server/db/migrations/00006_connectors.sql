-- +goose Up
create table accounts (
    id uuid primary key default gen_random_uuid(),
    connector text not null,
    name text not null,
    settings jsonb not null default '{}',
    secret text not null,
    identity text not null default '',
    delivered_at timestamptz,
    created_at timestamptz not null default now()
);

create table deliveries (
    account_id uuid not null references accounts on delete cascade,
    delivery text not null,
    created_at timestamptz not null default now(),
    primary key (account_id, delivery)
);

create table project_accounts (
    project_id uuid not null references projects on delete cascade,
    account_id uuid not null references accounts on delete cascade,
    created_at timestamptz not null default now(),
    primary key (project_id, account_id)
);

create table project_resources (
    project_id uuid not null references projects on delete cascade,
    account_id uuid not null references accounts on delete cascade,
    resource text not null,
    label text not null,
    created_at timestamptz not null default now(),
    primary key (project_id, account_id, resource)
);

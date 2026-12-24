-- +goose Up
create table owner (
    singleton boolean primary key default true check (singleton),
    password_salt bytea not null,
    password_hash bytea not null,
    created_at timestamptz not null default now()
);

create table setup_token (
    singleton boolean primary key default true check (singleton),
    token_hash bytea not null,
    created_at timestamptz not null default now()
);

create table devices (
    id uuid primary key default gen_random_uuid(),
    token_hash bytea not null unique,
    user_agent text not null,
    created_at timestamptz not null default now(),
    last_seen_at timestamptz not null default now()
);

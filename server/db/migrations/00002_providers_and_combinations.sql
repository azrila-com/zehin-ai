-- +goose Up
alter table owner add column wizard text not null default 'providers';
alter table owner add column time_zone text not null default 'UTC';

create table providers (
    name text primary key,
    version text,
    token text,
    api_key text,
    usage jsonb,
    usage_at timestamptz,
    limited_until timestamptz
);

create table combinations (
    id uuid primary key default gen_random_uuid(),
    provider text not null,
    model text not null,
    effort text not null,
    created_at timestamptz not null default now(),
    unique (provider, model, effort)
);

-- +goose Up
create table vapid (
    singleton boolean primary key default true check (singleton),
    public_key text not null,
    private_key text not null
);

create table push_subscriptions (
    device_id uuid primary key references devices on delete cascade,
    endpoint text not null,
    p256dh text not null,
    auth text not null,
    created_at timestamptz not null default now()
);

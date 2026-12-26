-- +goose Up
alter table notices add column about uuid references threads on delete cascade;

alter table steps add column threads uuid[] not null default '{}';

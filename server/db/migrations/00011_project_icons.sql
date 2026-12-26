-- +goose Up
alter table projects
    add column icon text not null default 'folder',
    add column color text not null default 'gray';

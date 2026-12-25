-- +goose Up
alter table projects
    add column coordinator_provider text,
    add column coordinator_model text,
    add column coordinator_effort text,
    add column thread_provider text,
    add column thread_model text,
    add column thread_effort text;

update projects
set coordinator_provider = combinations.provider,
    coordinator_model = combinations.model,
    coordinator_effort = combinations.effort
from combinations
where combinations.id = projects.coordinator_combination;

update projects
set thread_provider = combinations.provider,
    thread_model = combinations.model,
    thread_effort = combinations.effort
from combinations
where combinations.id = projects.thread_combination;

alter table projects
    alter column coordinator_provider set not null,
    alter column coordinator_model set not null,
    alter column coordinator_effort set not null,
    drop column coordinator_combination,
    drop column thread_combination;

alter table threads
    add column provider text,
    add column model text,
    add column effort text;

update threads
set provider = combinations.provider,
    model = combinations.model,
    effort = combinations.effort
from combinations
where combinations.id = threads.combination;

alter table threads drop column combination;

drop table combinations;

update owner set wizard = 'connectors' where wizard = 'combinations';

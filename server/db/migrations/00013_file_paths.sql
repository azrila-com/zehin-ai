-- +goose Up
alter table files
    add column author text not null default 'owner',
    add column step_id uuid references steps on delete set null,
    add column text boolean;

update files set author = 'thread' where thread_id is not null and message_id is null and not folder;

create index file_names on files (project_id, name);

-- +goose StatementBegin
do $$
declare
    twin record;
    stem text;
    ending text;
    mark text;
    number integer;
    renamed text;
begin
    for twin in
        select id, project_id, parent_id, folder, name, nth
        from (
            select files.*, row_number() over (partition by project_id, parent_id, name order by created_at, id) as nth
            from files
        ) ranked
        where nth > 1
        order by project_id, parent_id, name, nth
    loop
        stem := twin.name;
        ending := '';

        if not twin.folder and twin.name ~ '^.+\.[A-Za-z0-9]{1,10}$' then
            ending := substring(twin.name from '\.[A-Za-z0-9]{1,10}$');
            stem := left(twin.name, -char_length(ending));
        end if;

        if twin.nth = 2 then
            number := 1;
        end if;

        loop
            number := number + 1;
            mark := ' (' || number || ')' || ending;
            renamed := left(stem, 200 - char_length(mark));

            while octet_length(renamed) + octet_length(mark) > 255 loop
                renamed := left(renamed, -1);
            end loop;

            renamed := renamed || mark;

            exit when not exists (
                select from files
                where project_id = twin.project_id and parent_id is not distinct from twin.parent_id and name = renamed
            );
        end loop;

        update files set name = renamed where id = twin.id;
    end loop;
end
$$;
-- +goose StatementEnd

drop index file_names;

create unique index one_name_in_folder on files (project_id, parent_id, name) nulls not distinct;

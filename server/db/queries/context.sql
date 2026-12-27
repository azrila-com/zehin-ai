-- name: Instructions :many
select * from instructions where project_id = $1 order by created_at;

-- name: AddInstruction :one
insert into instructions (project_id, body) values ($1, $2) returning *;

-- name: EditInstruction :execrows
update instructions set body = $3 where project_id = $1 and id = $2;

-- name: DeleteInstruction :execrows
delete from instructions where project_id = $1 and id = $2;

-- name: Memories :many
select * from memories where project_id = $1 order by created_at;

-- name: AddMemory :one
insert into memories (project_id, body) values ($1, $2) returning *;

-- name: EditMemory :execrows
update memories set body = $3 where project_id = $1 and id = $2;

-- name: DeleteMemory :execrows
delete from memories where project_id = $1 and id = $2;

-- name: AddNote :exec
insert into notes (project_id, kind, body) values ($1, $2, $3);

-- name: Notes :many
select * from notes where project_id = $1 order by seq;

-- name: Files :many
select * from files where project_id = $1 order by folder desc, name;

-- name: File :one
select * from files where project_id = $1 and id = $2;

-- name: Child :one
select * from files where project_id = $1 and parent_id is not distinct from $2 and name = $3;

-- name: Children :many
select * from files where project_id = $1 and parent_id is not distinct from $2 order by folder desc, name;

-- name: FileTrail :many
with recursive trail as (
    select f.id, f.parent_id, 0 as height from files f where f.project_id = $1 and f.id = $2
    union all
    select parent.id, parent.parent_id, trail.height + 1
    from files parent join trail on parent.id = trail.parent_id
    where parent.project_id = $1
) cycle id set looped using seen
select files.* from files join trail on trail.id = files.id where not trail.looped order by trail.height desc;

-- name: LockFiles :exec
select pg_advisory_xact_lock(hashtextextended('files ' || sqlc.arg(project)::uuid::text, 0));

-- name: SaveFile :one
insert into files (id, project_id, parent_id, folder, name, size, media_type, text, author, step_id, message_id, thread_id)
values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
on conflict (id) do nothing
returning *;

-- name: MoveFile :exec
update files set parent_id = $3, name = $4 where project_id = $1 and id = $2;

-- name: UnexaminedFiles :many
select * from files where text is null and not folder;

-- name: SetFileText :exec
update files set text = $2 where id = $1;

-- name: DeleteFile :many
with recursive tree as (
    select f.id, f.folder from files f where f.project_id = $1 and f.id = $2
    union all
    select child.id, child.folder from files child join tree on child.parent_id = tree.id
), gone as (
    delete from files where id in (select id from tree) returning id, folder
)
select id from gone where not folder;

-- name: MessageFiles :many
select * from files where message_id = any(sqlc.arg(messages)::uuid[]) order by created_at;

-- name: Projects :many
select * from projects order by created_at;

-- name: Project :one
select * from projects where id = $1;

-- name: CreateProject :one
insert into projects (
    name, icon, color,
    coordinator_provider, coordinator_model, coordinator_effort,
    thread_provider, thread_model, thread_effort
)
values ($1, $2, $3, $4, $5, $6, $7, $8, $9)
returning *;

-- name: RenameProject :exec
update projects set name = $2 where id = $1;

-- name: SetProjectIcon :exec
update projects set icon = $2, color = $3 where id = $1;

-- name: SetProjectNotifications :exec
update projects set notify_requests = $2, notify_problems = $3, notify_resolved = $4 where id = $1;

-- name: SetProjectEnvironment :exec
update projects set network = $2, domains = $3, variables = $4, setup = $5 where id = $1;

-- name: RebuildProjectEnvironment :exec
update projects set rebuilds = rebuilds + 1 where id = $1;

-- name: SetProjectCache :exec
update projects set cache = $2 where id = $1;

-- name: ArchiveProject :exec
update projects set archived_at = now() where id = $1;

-- name: RestoreProject :exec
update projects set archived_at = null, restoring = true where id = $1;

-- name: SetRestored :exec
update projects set restoring = false where id = $1;

-- name: DeleteProject :execrows
delete from projects where id = $1 and name = $2;

-- name: SetProjectModels :exec
update projects
set coordinator_provider = $2, coordinator_model = $3, coordinator_effort = $4,
    thread_provider = $5, thread_model = $6, thread_effort = $7
where id = $1;

-- name: SetProjectGoal :exec
update projects set goal = $2 where id = $1;

-- name: SetProjectSession :exec
update projects
set claude_session = $2, codex_session = $3, last_provider = $4
where id = $1;

-- name: SaveMessage :execrows
insert into messages (id, project_id, thread_id, author, body, reply_to, quotes, mentions, step_id)
values ($1, $2, $3, $4, $5, $6, $7, $8, $9)
on conflict (id) do nothing;

-- name: Message :one
select * from messages where id = $1;

-- name: ChatMessages :many
select * from messages
where project_id = $1 and thread_id is null
order by seq;

-- name: ThreadMessages :many
select * from messages where thread_id = $1 order by seq;

-- name: EditQueuedMessage :execrows
update messages set body = $2
where id = $1 and author = 'owner' and step_id is null;

-- name: DeleteQueuedMessage :execrows
delete from messages
where id = $1 and author = 'owner' and step_id is null;

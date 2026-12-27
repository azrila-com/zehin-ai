-- name: Draft :one
select * from drafts where project_id = $1 and thread_id is not distinct from $2;

-- name: SaveDraft :one
insert into drafts (project_id, thread_id, body) values ($1, $2, $3)
on conflict (project_id, thread_id) do update
set body = excluded.body, revision = drafts.revision + 1, updated_at = now()
returning revision;

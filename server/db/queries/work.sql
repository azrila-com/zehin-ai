-- name: CreateThread :one
insert into threads (project_id, name, assignment, provider, model, effort, environment, repositories, branch, secret)
values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
returning *;

-- name: ThreadBySecret :one
select * from threads where secret = $1 and secret <> '';

-- name: SetThreadRepositories :exec
update threads set repositories = $2 where id = $1;

-- name: EnvironmentThreads :many
select * from threads where project_id = $1 and environment;

-- name: Thread :one
select * from threads where id = $1;

-- name: ProjectThread :one
select * from threads where project_id = $1 and id = $2;

-- name: Threads :many
select sqlc.embed(threads),
    exists (
        select from requests where requests.thread_id = threads.id and requests.state in ('open', 'chosen')
    ) as waiting,
    exists (
        select from steps where steps.thread_id = threads.id and steps.state = 'running'
    ) as working
from threads
where threads.project_id = $1
order by threads.seq;

-- name: ThreadFlags :one
select
    exists (
        select from requests where requests.thread_id = $1 and requests.state in ('open', 'chosen')
    ) as waiting,
    exists (
        select from steps where steps.thread_id = $1 and steps.state = 'running'
    ) as working;

-- name: SetThreadModel :exec
update threads set provider = $2, model = $3, effort = $4 where id = $1;

-- name: SetThreadWaiting :exec
update threads set waiting_on = $2, waiting_until = $3 where id = $1;

-- name: SetThreadSession :exec
update threads
set claude_session = $2, codex_session = $3, last_provider = $4
where id = $1;

-- name: ResolveThread :execrows
update threads set resolved_at = now(), waiting_on = null where id = $1 and resolved_at is null;

-- name: ReopenThread :execrows
update threads set resolved_at = null where id = $1 and resolved_at is not null;

-- name: StartStep :one
insert into steps (project_id, thread_id, provider, model, effort, attempt)
values ($1, $2, $3, $4, $5, $6)
returning *;

-- name: ProjectStep :one
select * from steps where project_id = $1 and id = $2;

-- name: SetStepContext :exec
update steps set context = $2 where id = $1;

-- name: LastContext :one
select context from steps
where project_id = $1 and thread_id is not distinct from $2 and seq < $3 and context <> ''
order by seq desc
limit 1;

-- name: RunningStep :one
select * from steps
where project_id = $1 and thread_id is not distinct from $2 and state = 'running';

-- name: RunningSteps :many
select * from steps where state = 'running';

-- name: ProjectRunningSteps :many
select * from steps where project_id = $1 and state = 'running';

-- name: SaveStepProgress :exec
update steps set output = $2, log = $3 where id = $1;

-- name: EndStep :exec
update steps
set state = $2, summary = $3, output = $4, log = $5, error = $6, ended_at = now()
where id = $1;

-- name: ChatSteps :many
select * from steps where project_id = $1 and thread_id is null and state <> 'retry' order by seq;

-- name: ThreadSteps :many
select * from steps where thread_id = $1 and state <> 'retry' order by seq;

-- name: LastStep :one
select * from steps
where project_id = $1 and thread_id is not distinct from $2
order by seq desc
limit 1;

-- name: SetStepThreads :exec
update steps
set threads = array(
    select distinct notices.about from notices
    where notices.step_id = steps.id and notices.about is not null
)
where steps.id = $1;

-- name: AddStepThread :exec
update steps set threads = array_append(threads, sqlc.arg(thread)::uuid)
where id = sqlc.arg(id) and not sqlc.arg(thread)::uuid = any(threads);

-- name: AddNotice :exec
insert into notices (project_id, thread_id, about, body, step_id) values ($1, $2, $3, $4, $5);

-- name: UnreadMessages :many
select * from messages
where project_id = $1 and thread_id is not distinct from $2 and author = 'owner' and step_id is null
order by seq;

-- name: UnreadNotices :many
select * from notices
where project_id = $1 and thread_id is not distinct from $2 and step_id is null
order by seq;

-- name: ReadMessages :exec
update messages set step_id = $3
where project_id = $1 and thread_id is not distinct from $2 and author = 'owner' and step_id is null;

-- name: ReadNotices :exec
update notices set step_id = $3
where project_id = $1 and thread_id is not distinct from $2 and step_id is null;

-- name: UnreadConversations :many
select distinct project_id, thread_id from messages where author = 'owner' and step_id is null
union
select distinct project_id, thread_id from notices where step_id is null;

-- name: RecentMessages :many
select * from messages
where project_id = $1 and thread_id is not distinct from $2
order by seq desc
limit $3;

-- name: History :many
select * from messages
where project_id = $1 and thread_id is not distinct from $2
    and (sqlc.narg(before)::bigint is null or seq < sqlc.narg(before))
    and (sqlc.narg(search)::text is null or body ilike '%' || sqlc.narg(search) || '%')
order by seq desc
limit $3;

-- name: RequeueMessages :exec
update messages set step_id = null where step_id = $1 and author = 'owner';

-- name: RequeueNotices :exec
update notices set step_id = null where step_id = $1;

-- name: ThreadReports :many
select * from messages where thread_id = $1 and author = 'thread' order by seq desc limit $2;

-- name: SetProjectLastProvider :exec
update projects set last_provider = $2 where id = $1;

-- name: OpenRequest :one
insert into requests (project_id, thread_id, step_id, kind, title, payload)
values ($1, $2, $3, $4, $5, $6)
returning *;

-- name: Request :one
select * from requests where id = $1;

-- name: ProjectRequests :many
select * from requests where project_id = $1 order by seq;

-- name: ThreadRequests :many
select * from requests where thread_id = $1 order by seq;

-- name: Inbox :many
select requests.*
from requests
join projects on projects.id = requests.project_id
where requests.state in ('open', 'chosen') and projects.archived_at is null
order by projects.created_at, requests.seq;

-- name: ChooseRequest :execrows
update requests
set state = 'chosen', decision = $2, acts_at = now() + interval '5 seconds'
where id = $1 and state = 'open';

-- name: UndoRequest :execrows
update requests
set state = 'open', decision = null, acts_at = null
where id = $1 and state = 'chosen' and acts_at > now();

-- name: SettleRequest :one
update requests
set state = 'settled'
where id = $1 and state = 'chosen'
returning *;

-- name: ChosenRequests :many
select * from requests where state = 'chosen' order by acts_at;

-- name: SetRequestPayload :exec
update requests set payload = $2 where id = $1;

-- name: SetRequestOutcome :exec
update requests set outcome = $2 where id = $1;

-- name: CloseRequest :execrows
update requests
set state = 'closed', outcome = $2
where id = $1 and state in ('open', 'chosen', 'held');

-- name: HoldRequests :exec
update requests
set state = 'held', decision = null, acts_at = null
where project_id = $1 and state in ('open', 'chosen');

-- name: HeldRequests :many
select * from requests where project_id = $1 and state = 'held' order by seq;

-- name: ReturnRequest :execrows
update requests set state = 'open', unchecked = false where project_id = $1 and id = $2 and state = 'held';

-- name: ReturnHeldRequests :execrows
update requests set state = 'open', unchecked = true where project_id = $1 and state = 'held';

-- name: CloseThreadRequests :execrows
update requests
set state = 'closed', outcome = $2
where thread_id = $1 and state in ('open', 'chosen');

-- name: CloseFailureRequests :execrows
update requests
set state = 'closed', outcome = $3
where project_id = $1 and thread_id is not distinct from $2 and kind = 'failure' and state = 'open';

-- name: LockRequest :one
select * from requests where id = $1 for update;

-- name: SettlePartRequest :exec
update requests set payload = $2, state = $3 where id = $1;

-- name: OpenRequests :many
select * from requests where project_id = $1 and state in ('open', 'chosen') order by seq;

-- name: WaitingCounts :many
select project_id, count(*)::int as waiting
from requests
where state in ('open', 'chosen')
group by project_id;

-- name: Allowlist :many
select * from allowlist where project_id = $1 order by connector, tool;

-- name: Allowed :one
select exists (
    select from allowlist where project_id = $1 and connector = $2 and tool = $3
);

-- name: Allow :exec
insert into allowlist (project_id, connector, tool) values ($1, $2, $3)
on conflict do nothing;

-- name: Disallow :execrows
delete from allowlist where project_id = $1 and connector = $2 and tool = $3;

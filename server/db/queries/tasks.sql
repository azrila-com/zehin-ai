-- name: Tasks :many
select * from tasks where project_id = $1 order by created_at;

-- name: Task :one
select * from tasks where project_id = $1 and id = $2;

-- name: CreateTask :one
insert into tasks (project_id, name, instructions, trigger, occurs, schedule, minutes, connector, account_id, events, tool, inputs, approved, next_at)
values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
returning *;

-- name: UpdateTask :exec
update tasks
set name = $2, instructions = $3, occurs = $4, schedule = $5, events = $6, next_at = $7
where id = $1;

-- name: DeleteTask :execrows
delete from tasks where project_id = $1 and id = $2;

-- name: ApproveTask :exec
update tasks set approved = true, next_at = $2 where id = $1;

-- name: DeleteUnapprovedTask :exec
delete from tasks where id = $1 and not approved;

-- name: PauseTask :execrows
update tasks set paused = true where project_id = $1 and id = $2;

-- name: ResumeTask :execrows
update tasks set paused = false, next_at = $3 where project_id = $1 and id = $2;

-- name: PauseProjectTasks :exec
update tasks set paused = true where project_id = $1;

-- name: DueTasks :many
select tasks.*
from tasks
join projects on projects.id = tasks.project_id
where tasks.next_at <= now() and tasks.approved and not tasks.paused and projects.archived_at is null;

-- name: ClaimTask :execrows
update tasks set next_at = $2, last_at = now() where id = $1 and next_at = $3;

-- name: SetTaskResult :exec
update tasks set result = $2 where id = $1;

-- name: TimedTasks :many
select * from tasks where trigger = 'schedule';

-- name: SetTaskNext :exec
update tasks set next_at = $2 where id = $1;

-- name: EventTasks :many
select tasks.*
from tasks
join projects on projects.id = tasks.project_id
join project_accounts on project_accounts.project_id = tasks.project_id and project_accounts.account_id = $1
where tasks.trigger = 'event' and tasks.connector = $2 and not tasks.paused and projects.archived_at is null;

-- name: MarkTaskRun :exec
update tasks set last_at = now() where id = $1;

-- name: Accounts :many
select * from accounts order by connector, created_at;

-- name: Account :one
select * from accounts where id = $1;

-- name: CreateAccount :one
insert into accounts (connector, name, settings, secret, identity) values ($1, $2, $3, $4, $5) returning *;

-- name: SaveDelivery :execrows
insert into deliveries (account_id, delivery) values ($1, $2)
on conflict do nothing;

-- name: MarkDelivered :exec
update accounts set delivered_at = now() where id = $1;

-- name: SetAccountSecret :execrows
update accounts set secret = $2 where id = $1;

-- name: DeleteAccount :execrows
delete from accounts where id = $1;

-- name: ProjectAccounts :many
select accounts.*
from accounts
join project_accounts on project_accounts.account_id = accounts.id
where project_accounts.project_id = $1
order by accounts.connector, accounts.created_at;

-- name: AccountProjects :many
select project_id from project_accounts where account_id = $1;

-- name: SelectAccount :exec
insert into project_accounts (project_id, account_id) values ($1, $2)
on conflict do nothing;

-- name: UnselectAccount :exec
delete from project_accounts where project_id = $1 and account_id = $2;

-- name: ProjectResources :many
select * from project_resources where project_id = $1 order by label;

-- name: SelectResource :exec
insert into project_resources (project_id, account_id, resource, label) values ($1, $2, $3, $4)
on conflict do nothing;

-- name: UnselectResource :exec
delete from project_resources where project_id = $1 and account_id = $2 and resource = $3;

-- name: UnselectAccountResources :exec
delete from project_resources where project_id = $1 and account_id = $2;

-- name: ClearAllowlist :exec
delete from allowlist where project_id = $1 and connector = $2;

-- name: OpenResourceRequests :many
select * from requests where project_id = $1 and kind = 'resource' and state = 'open' order by seq;

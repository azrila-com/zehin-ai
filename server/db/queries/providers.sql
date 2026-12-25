-- name: Wizard :one
select wizard from owner;

-- name: SetWizard :exec
update owner set wizard = $1;

-- name: Provider :one
select * from providers where name = $1;

-- name: Providers :many
select * from providers;

-- name: SetProviderVersion :exec
insert into providers (name, version) values ($1, $2)
on conflict (name) do update set version = excluded.version;

-- name: SetProviderToken :exec
insert into providers (name, token) values ($1, $2)
on conflict (name) do update set token = excluded.token;

-- name: SetProviderAPIKey :exec
insert into providers (name, api_key) values ($1, $2)
on conflict (name) do update set api_key = excluded.api_key;

-- name: SignOutProvider :exec
update providers set token = null, api_key = null where name = $1;

-- name: SetProviderUsage :exec
update providers set usage = $2, usage_at = now() where name = $1;

-- name: SetProviderLimit :exec
update providers set limited_until = $2 where name = $1;


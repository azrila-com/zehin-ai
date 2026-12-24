-- name: OwnerExists :one
select exists (select from owner);

-- name: Owner :one
select password_salt, password_hash from owner;

-- name: CreateOwner :exec
insert into owner (password_salt, password_hash, time_zone) values ($1, $2, $3);

-- name: TimeZone :one
select time_zone from owner;

-- name: SetTimeZone :exec
update owner set time_zone = $1;

-- name: SaveSetupToken :exec
insert into setup_token (token_hash) values ($1)
on conflict (singleton) do update set token_hash = excluded.token_hash, created_at = now();

-- name: UseSetupToken :execrows
delete from setup_token where token_hash = $1;

-- name: CreateDevice :exec
insert into devices (token_hash, user_agent) values ($1, $2);

-- name: DeviceByToken :one
select * from devices where token_hash = $1;

-- name: TouchDevice :exec
update devices set last_seen_at = now() where id = $1;

-- name: Devices :many
select sqlc.embed(devices), devices.id = sqlc.arg(current)::uuid as current
from devices
order by current desc, last_seen_at desc;

-- name: DeleteDevice :exec
delete from devices where id = $1;

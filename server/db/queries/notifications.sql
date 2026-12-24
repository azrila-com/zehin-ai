-- name: Vapid :one
select * from vapid;

-- name: SaveVapid :exec
insert into vapid (public_key, private_key) values ($1, $2)
on conflict do nothing;

-- name: SavePush :exec
insert into push_subscriptions (device_id, endpoint, p256dh, auth) values ($1, $2, $3, $4)
on conflict (device_id) do update set endpoint = excluded.endpoint, p256dh = excluded.p256dh, auth = excluded.auth;

-- name: DeletePush :exec
delete from push_subscriptions where device_id = $1;

-- name: DeletePushEndpoint :exec
delete from push_subscriptions where endpoint = $1;

-- name: HasPush :one
select exists (select from push_subscriptions where device_id = $1);

-- name: PushSubscriptions :many
select * from push_subscriptions;

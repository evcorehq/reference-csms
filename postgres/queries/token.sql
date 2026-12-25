-- name: GetToken :one
SELECT id, status, coalesce(group_id, '') AS group_id
FROM reference_csms.token
WHERE id_key = lower(sqlc.arg(id)::text);

-- name: PutToken :exec
INSERT INTO reference_csms.token (id, status, group_id)
VALUES (
    sqlc.arg(id), sqlc.arg(status), nullif(sqlc.arg(group_id)::text, '')
)
ON CONFLICT (id_key) DO UPDATE
SET
    id = excluded.id,
    status = excluded.status,
    group_id = excluded.group_id;

-- name: DeleteToken :execrows
DELETE FROM reference_csms.token
WHERE id_key = lower(sqlc.arg(id)::text);

-- name: ListTokens :many
SELECT id, status, coalesce(group_id, '') AS group_id
FROM reference_csms.token
ORDER BY id_key;

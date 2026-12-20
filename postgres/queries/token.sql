-- name: GetToken :one
SELECT id, status
FROM reference_csms.token
WHERE id_key = lower(sqlc.arg(id)::text);

-- name: PutToken :exec
INSERT INTO reference_csms.token (id, status)
VALUES (sqlc.arg(id), sqlc.arg(status))
ON CONFLICT (id_key) DO UPDATE
SET id = excluded.id, status = excluded.status;

-- name: DeleteToken :execrows
DELETE FROM reference_csms.token
WHERE id_key = lower(sqlc.arg(id)::text);

-- name: ListTokens :many
SELECT id, status
FROM reference_csms.token
ORDER BY id_key;

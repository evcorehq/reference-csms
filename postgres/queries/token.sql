-- name: GetToken :one
SELECT
    id, status, coalesce(group_id, '') AS group_id, balance, tariff,
    energy_transfer
FROM reference_csms.token
WHERE id_key = lower(sqlc.arg(id)::text);

-- name: PutToken :exec
INSERT INTO reference_csms.token (
    id, status, group_id, balance, tariff, energy_transfer
)
VALUES (
    sqlc.arg(id), sqlc.arg(status), nullif(sqlc.arg(group_id)::text, ''),
    sqlc.arg(balance), sqlc.arg(tariff), sqlc.arg(energy_transfer)
)
ON CONFLICT (id_key) DO UPDATE
SET
    id = excluded.id,
    status = excluded.status,
    group_id = excluded.group_id,
    balance = excluded.balance,
    tariff = excluded.tariff,
    energy_transfer = excluded.energy_transfer;

-- name: DeleteToken :execrows
DELETE FROM reference_csms.token
WHERE id_key = lower(sqlc.arg(id)::text);

-- name: ListTokens :many
SELECT
    id, status, coalesce(group_id, '') AS group_id, balance, tariff,
    energy_transfer
FROM reference_csms.token
ORDER BY id_key;

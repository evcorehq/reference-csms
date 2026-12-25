-- name: GetBootAnswer :one
SELECT status, interval_seconds
FROM reference_csms.boot_answer
WHERE station_key = lower(sqlc.arg(station_id)::text);

-- name: PutBootAnswer :exec
INSERT INTO reference_csms.boot_answer (station_key, status, interval_seconds)
VALUES (
    lower(sqlc.arg(station_id)::text),
    sqlc.arg(status),
    sqlc.arg(interval_seconds)
)
ON CONFLICT (station_key) DO UPDATE
SET status = excluded.status, interval_seconds = excluded.interval_seconds;

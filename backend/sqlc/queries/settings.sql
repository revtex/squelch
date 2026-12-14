-- name: GetSetting :one
SELECT
    "key",
    value
FROM settings
WHERE key = ?;

-- name: ListSettings :many
SELECT
    "key",
    value
FROM settings
ORDER BY key ASC;

-- name: UpsertSetting :exec
INSERT OR REPLACE INTO settings (key, value) VALUES (:key, :value);

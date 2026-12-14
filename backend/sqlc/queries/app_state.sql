-- name: GetAppState :one
SELECT
    id,
    setup_complete
FROM app_state
WHERE id = 1;

-- name: SetSetupComplete :exec
UPDATE app_state SET setup_complete = ?
WHERE id = 1;

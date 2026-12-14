-- name: GetUser :one
SELECT
    id,
    username,
    password_hash,
    role,
    disabled,
    systems_json,
    expiration,
    "limit",
    password_need_change,
    tg_selection_json,
    preferences_json,
    created_at,
    updated_at
FROM users
WHERE id = ?;

-- name: GetUserByUsername :one
SELECT
    id,
    username,
    password_hash,
    role,
    disabled,
    systems_json,
    expiration,
    "limit",
    password_need_change,
    tg_selection_json,
    preferences_json,
    created_at,
    updated_at
FROM users
WHERE username = ?;

-- name: ListUsers :many
SELECT
    id,
    username,
    password_hash,
    role,
    disabled,
    systems_json,
    expiration,
    "limit",
    password_need_change,
    tg_selection_json,
    preferences_json,
    created_at,
    updated_at
FROM users
ORDER BY id ASC;

-- name: CreateUser :one
INSERT INTO users (
    username,
    password_hash,
    role,
    disabled,
    systems_json,
    expiration,
    "limit",
    password_need_change,
    created_at,
    updated_at
) VALUES (
    :username,
    :password_hash,
    :role,
    :disabled,
    :systems_json,
    :expiration,
    :limit,
    :password_need_change,
    :created_at,
    :updated_at
) RETURNING id;

-- name: UpdateUser :exec
UPDATE users SET
    username = :username,
    role = :role,
    disabled = :disabled,
    systems_json = :systems_json,
    expiration = :expiration,
    "limit" = :limit,
    updated_at = :updated_at
WHERE id = :id;

-- name: UpdateUserPassword :exec
UPDATE users SET
    password_hash = :password_hash,
    password_need_change = 0,
    updated_at = :updated_at
WHERE id = :id;

-- name: DeleteUser :exec
DELETE FROM users
WHERE id = ?;

-- name: UpdateUserTGSelection :exec
UPDATE users SET
    tg_selection_json = :tg_selection_json,
    updated_at = :updated_at
WHERE id = :id;

-- name: UpdateUserPreferences :exec
UPDATE users SET
    preferences_json = :preferences_json,
    updated_at = :updated_at
WHERE id = :id;

-- name: AdminSetUserPassword :exec
-- An admin's reset: the new hash, and whether the user must pick their own
-- password at the next sign-in.
UPDATE users SET
    password_hash = :password_hash,
    password_need_change = :password_need_change,
    updated_at = :updated_at
WHERE id = :id;

-- name: SetUserPasswordNeedChange :exec
UPDATE users SET
    password_need_change = :password_need_change,
    updated_at = :updated_at
WHERE id = :id;

-- name: GetSystem :one
SELECT
    id,
    system_id,
    label,
    auto_populate_talkgroups,
    blacklists_json,
    led,
    "order"
FROM systems
WHERE id = ?;

-- name: GetSystemBySystemID :one
SELECT
    id,
    system_id,
    label,
    auto_populate_talkgroups,
    blacklists_json,
    led,
    "order"
FROM systems
WHERE system_id = ?;

-- name: GetSystemByLabel :one
SELECT
    id,
    system_id,
    label,
    auto_populate_talkgroups,
    blacklists_json,
    led,
    "order"
FROM systems
WHERE label = ?
ORDER BY id LIMIT 1;

-- name: ListSystems :many
SELECT
    id,
    system_id,
    label,
    auto_populate_talkgroups,
    blacklists_json,
    led,
    "order"
FROM systems
ORDER BY "order" ASC, id ASC;

-- name: CreateSystem :one
INSERT INTO systems (
    system_id,
    label,
    auto_populate_talkgroups,
    blacklists_json,
    led,
    "order"
) VALUES (
    :system_id,
    :label,
    :auto_populate_talkgroups,
    :blacklists_json,
    :led,
    :order
) RETURNING id;

-- name: UpdateSystem :exec
UPDATE systems SET
    system_id = :system_id,
    label = :label,
    auto_populate_talkgroups = :auto_populate_talkgroups,
    blacklists_json = :blacklists_json,
    led = :led,
    "order" = :order
WHERE id = :id;

-- name: DeleteSystem :exec
DELETE FROM systems
WHERE id = ?;

-- name: UpdateSystemOrder :exec
UPDATE systems SET "order" = ?
WHERE id = ?;

-- name: UpdateSystemBlacklists :exec
UPDATE systems SET blacklists_json = ?
WHERE id = ?;

-- name: CountTalkgroupsPerSystem :many
SELECT
    system_id,
    COUNT(*) AS talkgroups
FROM talkgroups
GROUP BY system_id;

-- name: CountUnitsPerSystem :many
SELECT
    system_id,
    COUNT(*) AS units
FROM units
GROUP BY system_id;

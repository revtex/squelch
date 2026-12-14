-- name: GetUnit :one
SELECT
    id,
    system_id,
    unit_id,
    label,
    "order"
FROM units
WHERE id = ?;

-- name: GetUnitBySystemAndUnitID :one
SELECT
    id,
    system_id,
    unit_id,
    label,
    "order"
FROM units
WHERE system_id = ? AND unit_id = ?;

-- name: ListUnitsBySystem :many
SELECT
    id,
    system_id,
    unit_id,
    label,
    "order"
FROM units
WHERE system_id = ?
ORDER BY "order" ASC, unit_id ASC;

-- name: CreateUnit :one
INSERT INTO units (
    system_id,
    unit_id,
    label,
    "order"
) VALUES (
    :system_id,
    :unit_id,
    :label,
    :order
) RETURNING id;

-- name: UpdateUnit :exec
UPDATE units SET
    unit_id = :unit_id,
    label = :label,
    "order" = :order
WHERE id = :id;

-- name: DeleteUnit :exec
DELETE FROM units
WHERE id = ?;

-- name: UpsertUnit :exec
INSERT INTO units (system_id, unit_id, label, "order")
VALUES (:system_id, :unit_id, :label, :order)
ON CONFLICT (system_id, unit_id) DO UPDATE SET
    label = COALESCE(excluded.label, units.label);

-- name: ListAllUnits :many
SELECT
    id,
    system_id,
    unit_id,
    label,
    "order"
FROM units
ORDER BY system_id ASC, "order" ASC, unit_id ASC;

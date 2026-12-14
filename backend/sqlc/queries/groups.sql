-- name: GetGroup :one
SELECT
    id,
    label
FROM groups
WHERE id = ?;

-- name: GetGroupByLabel :one
SELECT
    id,
    label
FROM groups
WHERE label = ?;

-- name: ListGroups :many
SELECT
    id,
    label
FROM groups
ORDER BY label ASC;

-- name: CreateGroup :one
INSERT INTO groups (label) VALUES (:label) RETURNING id;

-- name: UpdateGroup :exec
UPDATE groups SET label = :label
WHERE id = :id;

-- name: DeleteGroup :exec
DELETE FROM groups
WHERE id = ?;

-- name: ListGroupsWithUsage :many
SELECT
    g.id,
    g.label,
    COUNT(t.id) AS talkgroups
FROM groups AS g
LEFT JOIN talkgroups AS t ON g.id = t.group_id
GROUP BY g.id
ORDER BY g.label ASC;

-- name: CountTalkgroupsInGroup :one
SELECT COUNT(*) FROM talkgroups
WHERE group_id = ?;

-- name: MoveTalkgroupsToGroup :exec
UPDATE talkgroups SET group_id = sqlc.narg('to_group')
WHERE group_id = sqlc.arg('from_group');

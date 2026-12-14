-- name: GetTag :one
SELECT
    id,
    label
FROM tags
WHERE id = ?;

-- name: GetTagByLabel :one
SELECT
    id,
    label
FROM tags
WHERE label = ?;

-- name: ListTags :many
SELECT
    id,
    label
FROM tags
ORDER BY label ASC;

-- name: CreateTag :one
INSERT INTO tags (label) VALUES (:label) RETURNING id;

-- name: UpdateTag :exec
UPDATE tags SET label = :label
WHERE id = :id;

-- name: DeleteTag :exec
DELETE FROM tags
WHERE id = ?;

-- name: ListTagsWithUsage :many
SELECT
    tg.id,
    tg.label,
    COUNT(t.id) AS talkgroups
FROM tags AS tg
LEFT JOIN talkgroups AS t ON tg.id = t.tag_id
GROUP BY tg.id
ORDER BY tg.label ASC;

-- name: CountTalkgroupsWithTag :one
SELECT COUNT(*) FROM talkgroups
WHERE tag_id = ?;

-- name: MoveTalkgroupsToTag :exec
UPDATE talkgroups SET tag_id = sqlc.narg('to_tag')
WHERE tag_id = sqlc.arg('from_tag');

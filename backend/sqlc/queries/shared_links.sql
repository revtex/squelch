-- name: CreateSharedLink :one
INSERT INTO shared_links (call_id, user_id, token, created_at, expires_at)
VALUES (?, ?, ?, UNIXEPOCH(), ?)
ON CONFLICT (call_id) DO UPDATE SET call_id = call_id
RETURNING *;

-- name: GetSharedLinkByToken :one
SELECT
    sl.id,
    sl.call_id,
    sl.user_id,
    sl.token,
    sl.created_at,
    sl.expires_at,
    sl.opens,
    sl.last_opened_at,
    c.audio_path,
    c.audio_name,
    c.audio_type,
    c.date_time,
    c.frequency,
    c.duration,
    c.source,
    c.site,
    c.channel,
    c.decoder,
    s.label AS system_label,
    t.label AS talkgroup_label,
    t.name AS talkgroup_name
FROM shared_links AS sl
INNER JOIN calls AS c ON sl.call_id = c.id
LEFT JOIN systems AS s ON c.system_id = s.id
LEFT JOIN talkgroups AS t ON c.talkgroup_id = t.id
WHERE sl.token = ?;

-- name: GetSharedLinkByCallID :one
SELECT
    id,
    call_id,
    user_id,
    token,
    created_at,
    expires_at,
    opens,
    last_opened_at
FROM shared_links
WHERE call_id = ?;

-- name: DeleteSharedLink :exec
DELETE FROM shared_links
WHERE id = ?;

-- name: DeleteSharedLinkByCallID :exec
DELETE FROM shared_links
WHERE call_id = ?;

-- name: ListSharedLinks :many
SELECT
    sl.id,
    sl.call_id,
    sl.user_id,
    sl.token,
    sl.created_at,
    sl.expires_at,
    sl.opens,
    sl.last_opened_at,
    u.username AS shared_by,
    c.date_time,
    c.duration,
    s.label AS system_label,
    t.label AS talkgroup_label,
    t.name AS talkgroup_name
FROM shared_links AS sl
INNER JOIN users AS u ON sl.user_id = u.id
INNER JOIN calls AS c ON sl.call_id = c.id
LEFT JOIN systems AS s ON c.system_id = s.id
LEFT JOIN talkgroups AS t ON c.talkgroup_id = t.id
ORDER BY sl.created_at DESC;

-- name: TouchSharedLinkOpened :exec
UPDATE shared_links SET opens = opens + 1, last_opened_at = :now
WHERE id = :id;

-- name: RestoreSharedLink :exec
INSERT INTO shared_links (call_id, user_id, token, created_at, expires_at)
VALUES (:call_id, :user_id, :token, :created_at, :expires_at);

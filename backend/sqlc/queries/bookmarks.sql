-- name: ListBookmarksByUser :many
SELECT
    id,
    call_id,
    user_id,
    session_id,
    created_at
FROM bookmarks
WHERE user_id = ?
ORDER BY created_at DESC;

-- name: CreateBookmark :one
INSERT INTO bookmarks (call_id, user_id, session_id, created_at)
VALUES (:call_id, :user_id, :session_id, :created_at)
RETURNING id;

-- name: DeleteBookmarkByCallAndUser :exec
DELETE FROM bookmarks
WHERE call_id = ? AND user_id = ?;

-- name: GetBookmarkByCallAndUser :one
SELECT
    id,
    call_id,
    user_id,
    session_id,
    created_at
FROM bookmarks
WHERE call_id = ? AND user_id = ?;

-- name: ListBookmarkCallIDsByUser :many
SELECT call_id FROM bookmarks
WHERE user_id = ?
ORDER BY created_at DESC;

-- name: ListBookmarkCallsByUser :many
SELECT
    c.id,
    c.audio_path,
    c.audio_name,
    c.audio_type,
    c.date_time,
    c.frequency,
    c.duration,
    c.source,
    c.sources_json,
    c.frequencies_json,
    c.patches_json,
    c.system_id,
    c.talkgroup_id,
    c.site,
    c.channel,
    c.decoder,
    c.error_count,
    c.spike_count,
    c.talker_alias,
    c.api_key_id,
    s.label AS system_label,
    s.system_id AS system_radio_id,
    t.label AS talkgroup_label,
    t.name AS talkgroup_name,
    t.led AS talkgroup_led,
    t.talkgroup_id AS talkgroup_radio_id,
    tr.text AS transcript_text
FROM bookmarks AS b
INNER JOIN calls AS c ON b.call_id = c.id
LEFT JOIN systems AS s ON c.system_id = s.id
LEFT JOIN talkgroups AS t ON c.talkgroup_id = t.id
LEFT JOIN transcriptions AS tr ON c.id = tr.call_id
WHERE b.user_id = ?
ORDER BY b.created_at DESC
LIMIT 100;

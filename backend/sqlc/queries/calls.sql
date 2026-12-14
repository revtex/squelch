-- name: GetCall :one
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
    t.label AS talkgroup_label,
    t.name AS talkgroup_name
FROM calls AS c
LEFT JOIN systems AS s ON c.system_id = s.id
LEFT JOIN talkgroups AS t ON c.talkgroup_id = t.id
WHERE c.id = ?;

-- name: ListCalls :many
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
    c.api_key_id
FROM calls AS c
LEFT JOIN talkgroups AS tg ON c.talkgroup_id = tg.id
LEFT JOIN transcriptions AS tr ON c.id = tr.call_id
WHERE
    (
        sqlc.narg('system_ids_csv') IS NULL
        OR INSTR(',' || sqlc.narg('system_ids_csv') || ',', ',' || c.system_id || ',') > 0
    )
    AND (
        sqlc.narg('talkgroup_ids_csv') IS NULL
        OR INSTR(',' || sqlc.narg('talkgroup_ids_csv') || ',', ',' || c.talkgroup_id || ',') > 0
    )
    AND (
        sqlc.narg('group_ids_csv') IS NULL
        OR INSTR(',' || sqlc.narg('group_ids_csv') || ',', ',' || tg.group_id || ',') > 0
    )
    AND (
        sqlc.narg('tag_ids_csv') IS NULL
        OR INSTR(',' || sqlc.narg('tag_ids_csv') || ',', ',' || tg.tag_id || ',') > 0
    )
    -- The caller's grants: "system:talkgroup" row-ID pairs, "system:*" for a whole System.
    -- NULL allows every call; an empty list allows none. A call with no talkgroup matches
    -- only a whole-System grant.
    AND (
        sqlc.narg('grants_csv') IS NULL
        OR INSTR(',' || sqlc.narg('grants_csv') || ',', ',' || c.system_id || ':*,') > 0
        OR INSTR(
            ',' || sqlc.narg('grants_csv') || ',',
            ',' || c.system_id || ':' || c.talkgroup_id || ','
        ) > 0
    )
    AND (sqlc.narg('date_from') IS NULL OR c.date_time >= sqlc.narg('date_from'))
    AND (sqlc.narg('date_to') IS NULL OR c.date_time <= sqlc.narg('date_to'))
    AND (sqlc.narg('bookmark_user_id') IS NULL OR EXISTS (
        SELECT 1
        FROM bookmarks AS b
        WHERE b.call_id = c.id AND b.user_id = sqlc.narg('bookmark_user_id')
    ))
    AND (sqlc.narg('transcript') IS NULL OR tr.text LIKE '%' || sqlc.narg('transcript') || '%')
ORDER BY c.date_time DESC
LIMIT
    sqlc.narg('page_size')
    OFFSET sqlc.narg('page_offset');

-- name: ListCallsAsc :many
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
    c.api_key_id
FROM calls AS c
LEFT JOIN talkgroups AS tg ON c.talkgroup_id = tg.id
LEFT JOIN transcriptions AS tr ON c.id = tr.call_id
WHERE
    (
        sqlc.narg('system_ids_csv') IS NULL
        OR INSTR(',' || sqlc.narg('system_ids_csv') || ',', ',' || c.system_id || ',') > 0
    )
    AND (
        sqlc.narg('talkgroup_ids_csv') IS NULL
        OR INSTR(',' || sqlc.narg('talkgroup_ids_csv') || ',', ',' || c.talkgroup_id || ',') > 0
    )
    AND (
        sqlc.narg('group_ids_csv') IS NULL
        OR INSTR(',' || sqlc.narg('group_ids_csv') || ',', ',' || tg.group_id || ',') > 0
    )
    AND (
        sqlc.narg('tag_ids_csv') IS NULL
        OR INSTR(',' || sqlc.narg('tag_ids_csv') || ',', ',' || tg.tag_id || ',') > 0
    )
    -- The caller's grants: "system:talkgroup" row-ID pairs, "system:*" for a whole System.
    -- NULL allows every call; an empty list allows none. A call with no talkgroup matches
    -- only a whole-System grant.
    AND (
        sqlc.narg('grants_csv') IS NULL
        OR INSTR(',' || sqlc.narg('grants_csv') || ',', ',' || c.system_id || ':*,') > 0
        OR INSTR(
            ',' || sqlc.narg('grants_csv') || ',',
            ',' || c.system_id || ':' || c.talkgroup_id || ','
        ) > 0
    )
    AND (sqlc.narg('date_from') IS NULL OR c.date_time >= sqlc.narg('date_from'))
    AND (sqlc.narg('date_to') IS NULL OR c.date_time <= sqlc.narg('date_to'))
    AND (sqlc.narg('bookmark_user_id') IS NULL OR EXISTS (
        SELECT 1
        FROM bookmarks AS b
        WHERE b.call_id = c.id AND b.user_id = sqlc.narg('bookmark_user_id')
    ))
    AND (sqlc.narg('transcript') IS NULL OR tr.text LIKE '%' || sqlc.narg('transcript') || '%')
ORDER BY c.date_time ASC
LIMIT
    sqlc.narg('page_size')
    OFFSET sqlc.narg('page_offset');

-- name: CountCallsFiltered :one
SELECT COUNT(*)
FROM calls AS c
LEFT JOIN talkgroups AS tg ON c.talkgroup_id = tg.id
LEFT JOIN transcriptions AS tr ON c.id = tr.call_id
WHERE
    (
        sqlc.narg('system_ids_csv') IS NULL
        OR INSTR(',' || sqlc.narg('system_ids_csv') || ',', ',' || c.system_id || ',') > 0
    )
    AND (
        sqlc.narg('talkgroup_ids_csv') IS NULL
        OR INSTR(',' || sqlc.narg('talkgroup_ids_csv') || ',', ',' || c.talkgroup_id || ',') > 0
    )
    AND (
        sqlc.narg('group_ids_csv') IS NULL
        OR INSTR(',' || sqlc.narg('group_ids_csv') || ',', ',' || tg.group_id || ',') > 0
    )
    AND (
        sqlc.narg('tag_ids_csv') IS NULL
        OR INSTR(',' || sqlc.narg('tag_ids_csv') || ',', ',' || tg.tag_id || ',') > 0
    )
    -- The caller's grants: "system:talkgroup" row-ID pairs, "system:*" for a whole System.
    -- NULL allows every call; an empty list allows none. A call with no talkgroup matches
    -- only a whole-System grant.
    AND (
        sqlc.narg('grants_csv') IS NULL
        OR INSTR(',' || sqlc.narg('grants_csv') || ',', ',' || c.system_id || ':*,') > 0
        OR INSTR(
            ',' || sqlc.narg('grants_csv') || ',',
            ',' || c.system_id || ':' || c.talkgroup_id || ','
        ) > 0
    )
    AND (sqlc.narg('date_from') IS NULL OR c.date_time >= sqlc.narg('date_from'))
    AND (sqlc.narg('date_to') IS NULL OR c.date_time <= sqlc.narg('date_to'))
    AND (sqlc.narg('bookmark_user_id') IS NULL OR EXISTS (
        SELECT 1
        FROM bookmarks AS b
        WHERE b.call_id = c.id AND b.user_id = sqlc.narg('bookmark_user_id')
    ))
    AND (sqlc.narg('transcript') IS NULL OR tr.text LIKE '%' || sqlc.narg('transcript') || '%');

-- name: CreateCall :one
INSERT INTO calls (
    audio_path,
    audio_name,
    audio_type,
    date_time,
    frequency,
    duration,
    source,
    sources_json,
    frequencies_json,
    patches_json,
    system_id,
    talkgroup_id,
    site,
    channel,
    decoder,
    error_count,
    spike_count,
    talker_alias,
    api_key_id
) VALUES (
    :audio_path,
    :audio_name,
    :audio_type,
    :date_time,
    :frequency,
    :duration,
    :source,
    :sources_json,
    :frequencies_json,
    :patches_json,
    :system_id,
    :talkgroup_id,
    :site,
    :channel,
    :decoder,
    :error_count,
    :spike_count,
    :talker_alias,
    :api_key_id
) RETURNING id;

-- name: CountCalls :one
SELECT COUNT(*) FROM calls;

-- name: HasCallInTimeRange :one
SELECT EXISTS(
    SELECT 1
    FROM calls AS c
    WHERE
        c.system_id = ? AND c.talkgroup_id = ?
        AND c.date_time >= ? AND c.date_time <= ?
);

-- name: HasCallAtTimestamp :one
SELECT EXISTS(
    SELECT 1
    FROM calls AS c
    WHERE c.system_id = ? AND c.talkgroup_id = ? AND c.date_time = ?
);

-- name: GetCallIDsOlderThan :many
SELECT
    c.id,
    c.audio_path
FROM calls AS c
LEFT JOIN bookmarks AS b ON c.id = b.call_id
LEFT JOIN shared_links AS sl ON c.id = sl.call_id
WHERE c.date_time < ? AND b.id IS NULL AND sl.id IS NULL
ORDER BY c.date_time ASC
LIMIT 500;

-- name: DeleteCallBatch :exec
DELETE FROM calls
WHERE id = ?;

-- name: CountCallsPerAPIKeySince :many
SELECT
    api_key_id,
    COUNT(*) AS calls
FROM calls
WHERE api_key_id IS NOT NULL AND date_time >= ?
GROUP BY api_key_id;

-- name: OldestCallTime :one
SELECT CAST(COALESCE(MIN(date_time), 0) AS INTEGER) AS oldest FROM calls;

-- name: SystemCallStats :many
SELECT
    system_id,
    CAST(SUM(CASE WHEN date_time >= @since THEN 1 ELSE 0 END) AS INTEGER) AS calls_recent,
    CAST(MAX(date_time) AS INTEGER) AS last_call
FROM calls
GROUP BY system_id;

-- name: TalkgroupCallStats :many
SELECT
    talkgroup_id,
    CAST(SUM(CASE WHEN date_time >= @since THEN 1 ELSE 0 END) AS INTEGER) AS calls_recent,
    CAST(MAX(date_time) AS INTEGER) AS last_call,
    CAST(COALESCE(AVG(duration), 0) AS INTEGER) AS avg_duration
FROM calls
WHERE system_id = @system_id AND talkgroup_id IS NOT NULL
GROUP BY talkgroup_id;

-- name: UnitCallStats :many
SELECT
    source,
    CAST(MAX(date_time) AS INTEGER) AS last_call
FROM calls
WHERE system_id = @system_id AND source IS NOT NULL
GROUP BY source;

-- name: CountCallsSince :one
SELECT COUNT(*) FROM calls
WHERE date_time >= ?;

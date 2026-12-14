-- name: GetCallsPerHour :many
-- Returns call count per hour for the last 24 hours (24 rows, one per hour bucket).
SELECT
    (date_time / 3600) * 3600 AS hour_bucket,
    COUNT(*) AS call_count
FROM calls
WHERE date_time >= ?
GROUP BY hour_bucket
ORDER BY hour_bucket ASC;

-- name: GetActivityStats :one
-- Returns aggregate stats: today's calls, yesterday's calls up to the same
-- time of day (a fair comparison while today is still running), this
-- week's calls, total calls and when the newest call was made.
SELECT
    (
        SELECT COUNT(*) FROM calls AS c1
        WHERE c1.date_time >= @today_start
    ) AS calls_today,
    (
        SELECT COUNT(*) FROM calls AS c4
        WHERE c4.date_time >= @yesterday_start AND c4.date_time < @yesterday_until
    ) AS calls_yesterday,
    (
        SELECT COUNT(*) FROM calls AS c2
        WHERE c2.date_time >= @week_start
    ) AS calls_this_week,
    (SELECT COUNT(*) FROM calls) AS calls_total,
    (SELECT CAST(COALESCE(MAX(c3.date_time), 0) AS INTEGER) FROM calls AS c3) AS last_call_at;

-- name: GetTopTalkgroups :many
-- Returns top N busiest talkgroups (by call count) in a time range.
SELECT
    c.talkgroup_id,
    c.system_id,
    t.talkgroup_id AS talkgroup_number,
    t.label AS talkgroup_label,
    t.name AS talkgroup_name,
    s.label AS system_label,
    COUNT(*) AS call_count
FROM calls AS c
LEFT JOIN talkgroups AS t ON c.talkgroup_id = t.id
LEFT JOIN systems AS s ON c.system_id = s.id
WHERE c.date_time >= ?
GROUP BY c.talkgroup_id
ORDER BY call_count DESC
LIMIT ?;

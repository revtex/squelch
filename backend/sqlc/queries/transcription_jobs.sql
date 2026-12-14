-- name: UpsertTranscriptionJob :exec
-- A call handed to the transcriber (again): back to queued with a clean slate.
INSERT INTO transcription_jobs (call_id, status, error, model, duration_ms, created_at, finished_at)
VALUES
    (
        :call_id,
        :status,
        :error,
        :model,
        NULL,
        :created_at,
        CASE WHEN :status = 'queued' THEN NULL ELSE :created_at END
    )
ON CONFLICT (call_id) DO UPDATE SET
    status = excluded.status,
    error = excluded.error,
    model = excluded.model,
    duration_ms = NULL,
    created_at = excluded.created_at,
    finished_at = excluded.finished_at;

-- name: FinishTranscriptionJob :exec
UPDATE transcription_jobs
SET status = :status, error = :error, duration_ms = :duration_ms, finished_at = :finished_at
WHERE call_id = :call_id;

-- name: GetTranscriptionJob :one
SELECT
    id,
    call_id,
    status,
    error,
    model,
    duration_ms,
    created_at,
    finished_at,
    auto_retries
FROM transcription_jobs
WHERE call_id = ?;

-- name: ListTranscriptionJobs :many
-- Recent jobs with the call they belong to; an empty status lists them all.
SELECT
    j.call_id,
    j.status,
    j.error,
    j.model,
    j.duration_ms,
    j.created_at,
    j.finished_at,
    c.date_time AS call_time,
    CAST(COALESCE(c.duration, 0) AS INTEGER) AS call_duration_ms,
    s.label AS system_label,
    t.talkgroup_id AS talkgroup_number,
    t.label AS talkgroup_label
FROM transcription_jobs AS j
INNER JOIN calls AS c ON j.call_id = c.id
INNER JOIN systems AS s ON c.system_id = s.id
LEFT JOIN talkgroups AS t ON c.talkgroup_id = t.id
WHERE (@status = '' OR j.status = @status)
ORDER BY j.created_at DESC, j.id DESC
LIMIT @limit;

-- name: CountTranscriptionJobs :one
-- SUM over no rows is NULL, so each count is wrapped in COALESCE.
SELECT
    CAST(COALESCE(SUM(CASE WHEN status = 'queued' THEN 1 ELSE 0 END), 0) AS INTEGER) AS queued,
    CAST(
        COALESCE(
            SUM(CASE WHEN status = 'failed' AND finished_at >= @since THEN 1 ELSE 0 END), 0
        ) AS INTEGER
    ) AS failed_recent,
    CAST(
        COALESCE(
            SUM(CASE WHEN status = 'skipped' AND finished_at >= @since THEN 1 ELSE 0 END), 0
        ) AS INTEGER
    ) AS skipped_recent
FROM transcription_jobs;

-- name: ListQueuedTranscriptionJobs :many
-- Calls recorded as queued, oldest first. Read at startup, before anything
-- is queued, it is the calls a previous run took but never transcribed.
SELECT
    j.call_id,
    c.audio_path
FROM transcription_jobs AS j
INNER JOIN calls AS c ON j.call_id = c.id
WHERE j.status = 'queued'
ORDER BY j.call_id;

-- name: ListAutoRetryTranscriptionJobs :many
-- Failed calls go-whisper never saw because it could not be reached, newest
-- first, that still have automatic retries left. The first two texts are
-- the ones admin.plainJobError writes for an unreachable sidecar; the
-- patterns match the raw dial errors older releases stored instead.
SELECT
    j.call_id,
    c.audio_path
FROM transcription_jobs AS j
INNER JOIN calls AS c ON j.call_id = c.id
WHERE
    j.status = 'failed'
    AND (
        j.error IN ('sidecar not reachable', 'sidecar host unreachable')
        OR j.error LIKE '%connection refused%'
        OR j.error LIKE '%no route to host%'
        OR j.error LIKE '%network is unreachable%'
        OR (j.error LIKE '%dial tcp%' AND j.error LIKE '%timeout%')
    )
    AND j.auto_retries < @max_retries
ORDER BY j.call_id DESC
LIMIT @limit;

-- name: AddTranscriptionJobAutoRetry :exec
UPDATE transcription_jobs SET auto_retries = auto_retries + 1
WHERE call_id = ?;

-- name: DeleteTranscriptionJobsBefore :execrows
DELETE FROM transcription_jobs
WHERE status <> 'queued' AND created_at < ?;

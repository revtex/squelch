-- +migrate Up
-- The transcript search matches with a leading wildcard (LIKE '%' || ? || '%'),
-- which a B-tree index on the text cannot serve. The index only cost space and
-- write time for every transcript.
DROP INDEX IF EXISTS idx_transcriptions_text;

-- +migrate Down
CREATE INDEX IF NOT EXISTS idx_transcriptions_text ON transcriptions (text);

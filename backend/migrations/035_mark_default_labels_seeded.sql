-- +migrate Up
-- The seed package now inserts the default groups and tags once per database,
-- not on every start, so a default an admin deletes stays deleted. A database
-- already in use (it has a user, a group or a tag) has had its defaults: mark
-- it, so this upgrade does not bring deleted ones back. A new database has
-- none of those yet when its migrations run, so it is left unmarked and the
-- seed fills it.
INSERT OR IGNORE INTO settings (key, value)
SELECT
    'defaultLabelsSeeded' AS setting_key,
    'true' AS setting_value
WHERE
    EXISTS (SELECT 1 FROM users)
    OR EXISTS (SELECT 1 FROM groups)
    OR EXISTS (SELECT 1 FROM tags);

-- +migrate Down
DELETE FROM settings
WHERE key = 'defaultLabelsSeeded';

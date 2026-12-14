-- +migrate Up
-- A folder monitor's System and Talkgroup links had no ON DELETE rule, so
-- deleting a System or Talkgroup a monitor pointed at failed on the foreign
-- key, from the admin page and in a Replace restore alike. Deleting one now
-- clears the link instead, and the monitor stays. SQLite cannot change a
-- foreign key in place, so the table is rebuilt with the same columns, rows,
-- IDs and ID counter.
CREATE TABLE dirmonitors_new (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    directory TEXT NOT NULL,
    type TEXT NOT NULL,
    mask TEXT,
    extension TEXT,
    frequency INTEGER,
    delay INTEGER,
    delete_after INTEGER NOT NULL DEFAULT 0,
    use_polling INTEGER NOT NULL DEFAULT 0,
    disabled INTEGER NOT NULL DEFAULT 0,
    system_id INTEGER REFERENCES systems (id) ON DELETE SET NULL,
    talkgroup_id INTEGER REFERENCES talkgroups (id) ON DELETE SET NULL,
    "order" INTEGER NOT NULL DEFAULT 0
);

INSERT INTO
    dirmonitors_new (
        id, directory, type, mask, extension, frequency, delay, delete_after,
        use_polling, disabled, system_id, talkgroup_id, "order"
    )
SELECT
    id,
    directory,
    type,
    mask,
    extension,
    frequency,
    delay,
    delete_after,
    use_polling,
    disabled,
    system_id,
    talkgroup_id,
    "order"
FROM dirmonitors;

-- Keep the ID counter, so a deleted monitor's ID is never handed out again.
DELETE FROM sqlite_sequence
WHERE name = 'dirmonitors_new';

INSERT INTO sqlite_sequence (name, seq)
SELECT
    'dirmonitors_new' AS table_name,
    seq
FROM sqlite_sequence
WHERE name = 'dirmonitors';

DROP TABLE dirmonitors;

ALTER TABLE dirmonitors_new RENAME TO dirmonitors;

-- +migrate Down
CREATE TABLE dirmonitors_old (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    directory TEXT NOT NULL,
    type TEXT NOT NULL,
    mask TEXT,
    extension TEXT,
    frequency INTEGER,
    delay INTEGER,
    delete_after INTEGER NOT NULL DEFAULT 0,
    use_polling INTEGER NOT NULL DEFAULT 0,
    disabled INTEGER NOT NULL DEFAULT 0,
    system_id INTEGER REFERENCES systems (id),
    talkgroup_id INTEGER REFERENCES talkgroups (id),
    "order" INTEGER NOT NULL DEFAULT 0
);

INSERT INTO
    dirmonitors_old (
        id, directory, type, mask, extension, frequency, delay, delete_after,
        use_polling, disabled, system_id, talkgroup_id, "order"
    )
SELECT
    id,
    directory,
    type,
    mask,
    extension,
    frequency,
    delay,
    delete_after,
    use_polling,
    disabled,
    system_id,
    talkgroup_id,
    "order"
FROM dirmonitors;

DELETE FROM sqlite_sequence
WHERE name = 'dirmonitors_old';

INSERT INTO sqlite_sequence (name, seq)
SELECT
    'dirmonitors_old' AS table_name,
    seq
FROM sqlite_sequence
WHERE name = 'dirmonitors';

DROP TABLE dirmonitors;

ALTER TABLE dirmonitors_old RENAME TO dirmonitors;

// Command squelch-rekey re-encrypts secrets at rest after the v3.0.0
// change to the key-derivation inputs.
//
// It is deliberately a separate binary. The server never re-encrypts
// anything on its own: a process that silently rewrites every secret it
// finds is indistinguishable, from the outside, from one that has
// corrupted them. This tool does it once, on purpose, with a backup and
// a dry run first.
//
// Usage:
//
//	squelch-rekey -db /var/lib/squelch/squelch.db            # dry run
//	squelch-rekey -db /var/lib/squelch/squelch.db -apply     # rewrite
//
// The encryption key comes from -key, or SQUELCH_ENCRYPTION_KEY. It is
// the same key the server runs with; this tool does not change it, only
// what is derived from it.
package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite" // register "sqlite" driver

	"github.com/revtex/squelch/internal/auth"
)

// candidate is one encrypted value found in the database.
type candidate struct {
	table  string
	column string
	rowid  int64
	value  string
}

// ref names a candidate for an operator reading an error message.
func (c candidate) ref() string {
	return fmt.Sprintf("%s.%s rowid=%d", c.table, c.column, c.rowid)
}

func main() {
	if err := run(context.Background()); err != nil {
		fmt.Fprintf(os.Stderr, "\nsquelch-rekey: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	var (
		dbPath   = flag.String("db", os.Getenv("SQUELCH_DB_FILE"), "path to squelch.db (or SQUELCH_DB_FILE)")
		key      = flag.String("key", os.Getenv("SQUELCH_ENCRYPTION_KEY"), "encryption key (or SQUELCH_ENCRYPTION_KEY)")
		keyFile  = flag.String("key-file", os.Getenv("SQUELCH_ENCRYPTION_KEY_FILE"), "file holding the encryption key (or SQUELCH_ENCRYPTION_KEY_FILE)")
		apply    = flag.Bool("apply", false, "write the changes; without it, report and exit")
		backup   = flag.String("backup", "", "backup path (default: <db>.pre-rekey-<timestamp>)")
		noBackup = flag.Bool("no-backup", false, "skip the backup — only if you have taken one yourself")
	)
	flag.Parse()

	if *dbPath == "" {
		return errors.New("-db is required (or set SQUELCH_DB_FILE)")
	}
	// A key file is the better way to supply this, and it is what the
	// server supports, so the tool has to read it the same way — an
	// operator using the file pattern should not have to extract their
	// key onto a command line to run this.
	if *key == "" && *keyFile != "" {
		data, err := os.ReadFile(*keyFile) //nolint:gosec // G703: operator-supplied path; opening it is the point of this admin tool
		if err != nil {
			return fmt.Errorf("read encryption key file: %w", err)
		}
		*key = strings.TrimSpace(string(data))
		if *key == "" {
			return fmt.Errorf("encryption key file %s is empty", *keyFile)
		}
	}
	if *key == "" {
		return errors.New("no encryption key: pass -key or -key-file, or set\n" +
			"SQUELCH_ENCRYPTION_KEY or SQUELCH_ENCRYPTION_KEY_FILE.\n\n" +
			"This is the same key the server runs with. Without it the secrets\n" +
			"cannot be read, and this tool cannot help you")
	}
	if _, err := os.Stat(*dbPath); err != nil { //nolint:gosec // G703: operator-supplied path; opening it is the point of this admin tool
		return fmt.Errorf("database not found: %w", err)
	}

	db, err := sql.Open("sqlite", *dbPath+"?_pragma=busy_timeout(5000)")
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer db.Close()

	var integrity string
	if err := db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&integrity); err != nil {
		return fmt.Errorf("integrity check: %w", err)
	}
	if integrity != "ok" {
		return fmt.Errorf("integrity check failed (%s) — do not run this tool on a damaged database", integrity)
	}

	found, err := scan(ctx, db)
	if err != nil {
		return err
	}
	if len(found) == 0 {
		fmt.Println("No encrypted values found. Nothing to do.")
		return nil
	}

	var pending, done []candidate
	for _, c := range found {
		switch {
		case decryptsWith(auth.DecryptString, c.value, *key):
			done = append(done, c)
		case decryptsWith(decryptLegacy, c.value, *key):
			pending = append(pending, c)
		default:
			return fmt.Errorf("cannot decrypt %s with either the current or the pre-v3.0.0 scheme.\n\n"+
				"That means the encryption key does not match this database, or the value is\n"+
				"damaged. Nothing has been changed. Check SQUELCH_ENCRYPTION_KEY against the\n"+
				"one the server was last running with", c.ref())
		}
	}

	fmt.Printf("Found %d encrypted value(s): %d already current, %d to re-encrypt.\n",
		len(found), len(done), len(pending))
	for _, c := range pending {
		fmt.Printf("  re-encrypt  %s\n", c.ref())
	}
	for _, c := range done {
		fmt.Printf("  up to date  %s\n", c.ref())
	}

	if len(pending) == 0 {
		fmt.Println("\nEverything is already on the current scheme. Nothing to do.")
		return nil
	}
	if !*apply {
		fmt.Println("\nDry run — nothing was written. Re-run with -apply to make these changes.")
		return nil
	}

	if !*noBackup {
		path := *backup
		if path == "" {
			path = fmt.Sprintf("%s.pre-rekey-%s", *dbPath, time.Now().UTC().Format("20060102T150405Z"))
		}
		if err := backupTo(ctx, db, path); err != nil {
			return fmt.Errorf("backup: %w", err)
		}
		fmt.Printf("\nBackup written to %s\n", path)
	}

	if err := rewrite(ctx, db, pending, *key); err != nil {
		return err
	}
	fmt.Printf("Re-encrypted %d value(s). Start the server normally.\n", len(pending))
	return nil
}

// scan finds every TEXT-ish column in every user table and collects the
// values carrying the "enc::" prefix.
//
// Deliberately generic rather than a hard-coded list of the three places
// secrets live today: a column added later would otherwise be missed
// silently, and a missed secret is one that stops working.
func scan(ctx context.Context, db *sql.DB) ([]candidate, error) {
	tables, err := listTables(ctx, db)
	if err != nil {
		return nil, err
	}
	var found []candidate
	for _, table := range tables {
		cols, err := textColumns(ctx, db, table)
		if err != nil {
			return nil, err
		}
		for _, col := range cols {
			vals, err := encryptedValues(ctx, db, table, col)
			if errors.Is(err, errNoRowid) {
				continue
			}
			if err != nil {
				return nil, err
			}
			found = append(found, vals...)
		}
	}
	return found, nil
}

// listTables returns the name of every user table.
func listTables(ctx context.Context, db *sql.DB) ([]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%'`)
	if err != nil {
		return nil, fmt.Errorf("list tables: %w", err)
	}
	defer rows.Close()
	var tables []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		tables = append(tables, t)
	}
	return tables, rows.Err()
}

// errNoRowid marks a table the rowid query can't read. A WITHOUT ROWID table
// has no rowid; nothing Squelch stores secrets in is one, so scan skips it
// rather than failing.
var errNoRowid = errors.New("table has no rowid")

// encryptedValues returns the "enc::" values in one column of one table.
func encryptedValues(ctx context.Context, db *sql.DB, table, col string) ([]candidate, error) {
	//nolint:gosec // G202: identifiers cannot be bound; these come from sqlite_master/table_info and are quoted by quoteIdent
	q := "SELECT rowid, " + quoteIdent(col) + " FROM " + quoteIdent(table) +
		" WHERE " + quoteIdent(col) + " LIKE 'enc::%'"
	rows, err := db.QueryContext(ctx, q) //nolint:gosec // G701: see quoteIdent; no user input reaches q
	if err != nil {
		return nil, fmt.Errorf("%s.%s: %w (%w)", table, col, errNoRowid, err)
	}
	defer rows.Close()
	var found []candidate
	for rows.Next() {
		c := candidate{table: table, column: col}
		if err := rows.Scan(&c.rowid, &c.value); err != nil {
			return nil, err
		}
		found = append(found, c)
	}
	return found, rows.Err()
}

// quoteIdent quotes a table or column name for SQLite. Identifiers cannot be
// bound as parameters, so they are quoted instead: wrapped in double quotes,
// with any double quote inside doubled. The names come from sqlite_master
// and table_info, never from user input.
func quoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// textColumns returns the columns of table whose declared type can hold a
// string. SQLite is loosely typed, so this is a filter, not a guarantee.
func textColumns(ctx context.Context, db *sql.DB, table string) ([]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT name, type FROM pragma_table_info(?)`, table)
	if err != nil {
		return nil, fmt.Errorf("table_info %s: %w", table, err)
	}
	defer rows.Close()

	var cols []string
	for rows.Next() {
		var name, typ string
		if err := rows.Scan(&name, &typ); err != nil {
			return nil, err
		}
		if holdsText(typ) {
			cols = append(cols, name)
		}
	}
	return cols, rows.Err()
}

// holdsText reports whether a declared SQLite column type can hold a string.
func holdsText(declared string) bool {
	t := strings.ToUpper(declared)
	return t == "" || strings.Contains(t, "CHAR") || strings.Contains(t, "TEXT") ||
		strings.Contains(t, "CLOB") || strings.Contains(t, "BLOB")
}

// decryptsWith reports whether fn can read value under passphrase.
func decryptsWith(fn func(string, string) (string, error), value, passphrase string) bool {
	_, err := fn(value, passphrase)
	return err == nil
}

// backupTo writes a consistent copy of the database, WAL included.
// VACUUM INTO is used rather than copying the file: it produces a single
// clean database even while a -wal and -shm exist beside the original.
func backupTo(ctx context.Context, db *sql.DB, path string) error {
	if _, err := os.Stat(path); err == nil { //nolint:gosec // G703: operator-supplied path; opening it is the point of this admin tool
		return fmt.Errorf("%s already exists — refusing to overwrite a backup", path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { //nolint:gosec // G703: operator-supplied path; opening it is the point of this admin tool
		return err
	}
	_, err := db.ExecContext(ctx, "VACUUM INTO ?", path)
	return err
}

// rewrite re-encrypts every pending value in one transaction. All of them
// change or none do: a half-migrated database has no way to tell which
// half is which.
func rewrite(ctx context.Context, db *sql.DB, pending []candidate, passphrase string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op once committed

	for _, c := range pending {
		plain, err := decryptLegacy(c.value, passphrase)
		if err != nil {
			return fmt.Errorf("decrypt %s: %w", c.ref(), err)
		}
		enc, err := auth.EncryptString(plain, passphrase)
		if err != nil {
			return fmt.Errorf("encrypt %s: %w", c.ref(), err)
		}
		//nolint:gosec // G202: identifiers cannot be bound; these come from sqlite_master/table_info and are quoted by quoteIdent
		q := "UPDATE " + quoteIdent(c.table) + " SET " + quoteIdent(c.column) + " = ? WHERE rowid = ?"
		if _, err := tx.ExecContext(ctx, q, enc, c.rowid); err != nil {
			return fmt.Errorf("update %s: %w", c.ref(), err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

package db_test

import (
	"database/sql"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/revtex/squelch/internal/db"
	"github.com/revtex/squelch/migrations"
	_ "modernc.org/sqlite"
)

// Every migration can be rolled back with its Down section, newest first, and applied again,
// ending at the same schema (docs/adr/0012).
func TestMigrations_DownThenUpAgain(t *testing.T) {
	path := filepath.Join(t.TempDir(), "squelch.db")
	first := openSchema(t, path)

	sqlDB := openDB(t, path)
	names := migrationNames(t)
	for i := len(names) - 1; i >= 0; i-- {
		rollBack(t, sqlDB, names[i])
	}
	if left := tableNames(t, sqlDB); !slices.Equal(left, []string{"schema_migrations"}) {
		t.Fatalf("tables left after every Down section: %v", left)
	}
	closeDB(t, sqlDB)

	if again := openSchema(t, path); again != first {
		t.Errorf("schema after down and up again differs:\nfirst:\n%s\nagain:\n%s", first, again)
	}
}

// sqlc reads backend/sqlc/schema/schema.sql, kept by hand. It must describe the database the
// migrations build: the same tables, columns and indexes (column order aside).
func TestSchemaSQL_MatchesMigrations(t *testing.T) {
	migrated := openDB(t, filepath.Join(t.TempDir(), "squelch.db"))
	defer closeDB(t, migrated)

	text, err := os.ReadFile(filepath.Join("..", "..", "sqlc", "schema", "schema.sql"))
	if err != nil {
		t.Fatal(err)
	}
	fromSchema, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer closeDB(t, fromSchema)
	if _, err := fromSchema.Exec(string(text)); err != nil {
		t.Fatalf("schema.sql: %v", err)
	}

	for _, table := range tableNames(t, migrated) {
		if table == "schema_migrations" {
			continue
		}
		if got, want := describeTable(t, fromSchema, table), describeTable(t, migrated, table); got != want {
			t.Errorf("schema.sql's %s differs from the migrations:\nschema.sql:\n%s\nmigrations:\n%s", table, got, want)
		}
	}
	if extra := missingFrom(tableNames(t, fromSchema), tableNames(t, migrated)); len(extra) > 0 {
		t.Errorf("tables in schema.sql that no migration creates: %v", extra)
	}
}

func openDB(t *testing.T, path string) *sql.DB {
	t.Helper()
	sqlDB, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	return sqlDB
}

func closeDB(t *testing.T, sqlDB *sql.DB) {
	t.Helper()
	if err := sqlDB.Close(); err != nil {
		t.Error(err)
	}
}

// openSchema opens (and so migrates) the database at path and describes its whole schema.
func openSchema(t *testing.T, path string) string {
	t.Helper()
	sqlDB := openDB(t, path)
	defer closeDB(t, sqlDB)
	var b strings.Builder
	for _, table := range tableNames(t, sqlDB) {
		fmt.Fprintf(&b, "%s\n%s", table, describeTable(t, sqlDB, table))
	}
	return b.String()
}

func migrationNames(t *testing.T) []string {
	t.Helper()
	names, err := fs.Glob(migrations.FS, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(names)
	return names
}

// rollBack runs the Down section of migration name and forgets that it was applied.
func rollBack(t *testing.T, sqlDB *sql.DB, name string) {
	t.Helper()
	text, err := migrations.FS.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	down := downSection(string(text))
	if strings.TrimSpace(down) == "" {
		t.Fatalf("%s has no Down section", name)
	}
	if _, err := sqlDB.Exec(down); err != nil {
		t.Fatalf("%s Down: %v", name, err)
	}
	if _, err := sqlDB.Exec(`DELETE FROM schema_migrations WHERE version = ?`, name); err != nil {
		t.Fatal(err)
	}
}

// downSection returns the SQL after the "-- +migrate Down" marker.
func downSection(content string) string {
	_, down, found := strings.Cut(content, "-- +migrate Down")
	if !found {
		return ""
	}
	return down
}

func tableNames(t *testing.T, sqlDB *sql.DB) []string {
	t.Helper()
	return strings.Fields(queryLines(t, sqlDB,
		`SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name`))
}

// describeTable lists a table's columns (sorted, so order doesn't count) and its indexes.
func describeTable(t *testing.T, sqlDB *sql.DB, table string) string {
	t.Helper()
	columns := strings.Split(queryLines(t, sqlDB, `SELECT name || ' ' || upper(type) || ' notnull=' || "notnull"
		|| ' default=' || coalesce(dflt_value, '-') || ' pk=' || pk FROM pragma_table_info(?)`, table), "\n")
	sort.Strings(columns)
	indexes := queryLines(t, sqlDB, `SELECT il."unique" || ' ' || group_concat(ii.name, ',')
		FROM pragma_index_list(?) AS il, pragma_index_info(il.name) AS ii
		GROUP BY il.name ORDER BY 1`, table)
	return "  columns: " + strings.Join(columns, "; ") + "\n  indexes: " + indexes + "\n"
}

// queryLines returns the first column of every row, one a line.
func queryLines(t *testing.T, sqlDB *sql.DB, query string, args ...any) string {
	t.Helper()
	rows, err := sqlDB.Query(query, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var lines []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		lines = append(lines, line)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return strings.Join(lines, "\n")
}

func missingFrom(have, want []string) []string {
	var out []string
	for _, name := range have {
		if !slices.Contains(want, name) {
			out = append(out, name)
		}
	}
	return out
}

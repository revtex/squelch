package seed_test

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/revtex/squelch/internal/db"
	"github.com/revtex/squelch/internal/seed"
	"github.com/revtex/squelch/migrations"
)

func openDB(t *testing.T) (*sql.DB, *db.Queries) {
	t.Helper()
	sqlDB, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	return sqlDB, db.New(sqlDB)
}

func runSeed(t *testing.T, sqlDB *sql.DB) {
	t.Helper()
	if err := seed.Seed(context.Background(), sqlDB); err != nil {
		t.Fatalf("Seed: %v", err)
	}
}

func hasGroup(t *testing.T, q *db.Queries, label string) bool {
	t.Helper()
	_, err := q.GetGroupByLabel(context.Background(), label)
	if errors.Is(err, sql.ErrNoRows) {
		return false
	}
	if err != nil {
		t.Fatal(err)
	}
	return true
}

func TestSeedFillsANewDatabase(t *testing.T) {
	sqlDB, q := openDB(t)
	runSeed(t, sqlDB)

	if !hasGroup(t, q, "Fire") {
		t.Error("default group Fire not seeded")
	}
	if _, err := q.GetTagByLabel(context.Background(), "Law Dispatch"); err != nil {
		t.Errorf("default tag Law Dispatch not seeded: %v", err)
	}
	if _, err := q.GetSetting(context.Background(), "pruneDays"); err != nil {
		t.Errorf("default setting pruneDays not seeded: %v", err)
	}
	if _, err := q.GetSetting(context.Background(), seed.LabelsSeededKey); err != nil {
		t.Errorf("%s not recorded: %v", seed.LabelsSeededKey, err)
	}
}

// TestSeedKeepsADeletedDefaultGroupDeleted is the regression for seed
// putting back, on every start, a default group an admin had deleted.
func TestSeedKeepsADeletedDefaultGroupDeleted(t *testing.T) {
	sqlDB, q := openDB(t)
	runSeed(t, sqlDB)
	g, err := q.GetGroupByLabel(context.Background(), "Fire")
	if err != nil {
		t.Fatal(err)
	}
	if err := q.DeleteGroup(context.Background(), g.ID); err != nil {
		t.Fatal(err)
	}

	runSeed(t, sqlDB)

	if hasGroup(t, q, "Fire") {
		t.Error("a deleted default group came back on the next start")
	}
}

func TestSeedStillAddsMissingSettings(t *testing.T) {
	sqlDB, q := openDB(t)
	runSeed(t, sqlDB)
	if _, err := sqlDB.Exec(`DELETE FROM settings WHERE key = 'pruneDays'`); err != nil {
		t.Fatal(err)
	}

	runSeed(t, sqlDB)

	if _, err := q.GetSetting(context.Background(), "pruneDays"); err != nil {
		t.Errorf("a default setting missing from an existing install was not added: %v", err)
	}
}

// migrationUp returns the Up section of one embedded migration.
func migrationUp(t *testing.T, name string) string {
	t.Helper()
	raw, err := migrations.FS.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	up, _, _ := strings.Cut(string(raw), "-- +migrate Down")
	return up
}

// TestMarkMigrationProtectsAnExistingInstall checks migration 035 on a
// database that was in use before it: the marker is set, so the upgrade
// does not put back a default group the admin had deleted.
func TestMarkMigrationProtectsAnExistingInstall(t *testing.T) {
	sqlDB, q := openDB(t)
	runSeed(t, sqlDB)
	g, err := q.GetGroupByLabel(context.Background(), "Fire")
	if err != nil {
		t.Fatal(err)
	}
	if err := q.DeleteGroup(context.Background(), g.ID); err != nil {
		t.Fatal(err)
	}
	// Stand in for a database from before the marker existed.
	if _, err := sqlDB.Exec(`DELETE FROM settings WHERE key = ?`, seed.LabelsSeededKey); err != nil {
		t.Fatal(err)
	}

	if _, err := sqlDB.Exec(migrationUp(t, "035_mark_default_labels_seeded.sql")); err != nil {
		t.Fatalf("migration 035: %v", err)
	}
	runSeed(t, sqlDB)

	if hasGroup(t, q, "Fire") {
		t.Error("the upgrade put back a default group the admin had deleted")
	}
}

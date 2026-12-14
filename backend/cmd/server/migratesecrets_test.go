package main

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/revtex/squelch/internal/admin"
	"github.com/revtex/squelch/internal/auth"
	"github.com/revtex/squelch/internal/db"
)

const testEncKey = "test-encryption-key"

func secretsTestDB(t *testing.T) (*sql.DB, *db.Queries) {
	t.Helper()
	sqlDB, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	return sqlDB, db.New(sqlDB)
}

// seedTRInstance inserts an instance whose broker password is stored in
// the given raw form.
func seedTRInstance(t *testing.T, q *db.Queries, password string) int64 {
	t.Helper()
	ctx := context.Background()
	row, err := q.CreateTRInstance(ctx, db.CreateTRInstanceParams{
		Label:       "test-instance",
		InstanceID:  "tr-1",
		BrokerUrl:   "tcp://localhost:1883",
		BaseTopic:   "trunk_recorder",
		Username:    sql.NullString{String: "user", Valid: true},
		PasswordEnc: sql.NullString{String: password, Valid: password != ""},
		Enabled:     1,
		CreatedAt:   time.Now().Unix(),
		UpdatedAt:   time.Now().Unix(),
	})
	if err != nil {
		t.Fatalf("create tr instance: %v", err)
	}
	return row.ID
}

// TestMigrateSecretsEncryptsTRPassword is the regression for a gap that
// shipped with the MQTT integration: migrateSecrets covered settings and
// downstreams but not tr_instances, so enabling encryption on a
// deployment that already had an instance configured left its broker
// password in plaintext indefinitely.
func TestMigrateSecretsEncryptsTRPassword(t *testing.T) {
	sqlDB, q := secretsTestDB(t)
	id := seedTRInstance(t, q, "broker-pw")

	if err := migrateSecrets(context.Background(), q, sqlDB, testEncKey); err != nil {
		t.Fatalf("migrateSecrets: %v", err)
	}

	row, err := q.GetTRInstance(context.Background(), id)
	if err != nil {
		t.Fatalf("get instance: %v", err)
	}
	if !auth.IsEncrypted(row.PasswordEnc.String) {
		t.Fatalf("broker password was not encrypted: %q", row.PasswordEnc.String)
	}
	plain, err := auth.DecryptString(row.PasswordEnc.String, testEncKey)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	if plain != "broker-pw" {
		t.Fatalf("password changed through migration: got %q", plain)
	}
}

func TestMigrateSecretsLeavesEncryptedTRPasswordAlone(t *testing.T) {
	sqlDB, q := secretsTestDB(t)
	enc, err := auth.EncryptString("broker-pw", testEncKey)
	if err != nil {
		t.Fatal(err)
	}
	id := seedTRInstance(t, q, enc)

	if err := migrateSecrets(context.Background(), q, sqlDB, testEncKey); err != nil {
		t.Fatalf("migrateSecrets: %v", err)
	}

	row, err := q.GetTRInstance(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if row.PasswordEnc.String != enc {
		t.Error("an already-encrypted password was rewritten")
	}
}

func TestMigrateSecretsRejectsTRPasswordItCannotDecrypt(t *testing.T) {
	sqlDB, q := secretsTestDB(t)
	enc, err := auth.EncryptString("broker-pw", "a-different-key")
	if err != nil {
		t.Fatal(err)
	}
	seedTRInstance(t, q, enc)

	if err := migrateSecrets(context.Background(), q, sqlDB, testEncKey); err == nil {
		t.Fatal("expected an error for a password encrypted under another key")
	}
}

func TestMigrateSecretsNoKeyRejectsEncryptedTRPassword(t *testing.T) {
	sqlDB, q := secretsTestDB(t)
	enc, err := auth.EncryptString("broker-pw", testEncKey)
	if err != nil {
		t.Fatal(err)
	}
	seedTRInstance(t, q, enc)

	// Starting with no key at all, against a database that holds an
	// encrypted password, must fail rather than silently ignore it.
	if err := migrateSecrets(context.Background(), q, sqlDB, ""); err == nil {
		t.Fatal("expected an error when an encrypted password has no key configured")
	}
}

func TestMigrateSecretsIgnoresInstanceWithNoPassword(t *testing.T) {
	sqlDB, q := secretsTestDB(t)
	seedTRInstance(t, q, "")

	if err := migrateSecrets(context.Background(), q, sqlDB, testEncKey); err != nil {
		t.Fatalf("migrateSecrets: %v", err)
	}
}

// TestMigrateSecretsEncryptsWebhookSecret is the regression for webhook
// secrets being left out of the start-up pass: one saved before
// encryption was enabled stayed in plaintext.
func TestMigrateSecretsEncryptsWebhookSecret(t *testing.T) {
	sqlDB, q := secretsTestDB(t)
	ctx := context.Background()
	id, err := q.CreateWebhook(ctx, db.CreateWebhookParams{
		Url: "http://hook.test", Type: "generic", Label: "ops",
		Secret: sql.NullString{String: "hook-secret", Valid: true},
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := migrateSecrets(ctx, q, sqlDB, testEncKey); err != nil {
		t.Fatalf("migrateSecrets: %v", err)
	}

	row, err := q.GetWebhook(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := auth.DecryptString(row.Secret.String, testEncKey)
	if err != nil || plain != "hook-secret" {
		t.Fatalf("webhook secret not encrypted intact: %q (%v)", row.Secret.String, err)
	}
	if row.Label != "ops" || row.Url != "http://hook.test" {
		t.Errorf("other webhook fields changed: %+v", row)
	}
}

func TestMigrateSecretsNoKeyRejectsEncryptedWebhookSecret(t *testing.T) {
	sqlDB, q := secretsTestDB(t)
	enc, err := auth.EncryptString("hook-secret", testEncKey)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.CreateWebhook(context.Background(), db.CreateWebhookParams{
		Url: "http://hook.test", Type: "generic", Secret: sql.NullString{String: enc, Valid: true},
	}); err != nil {
		t.Fatal(err)
	}
	if err := migrateSecrets(context.Background(), q, sqlDB, ""); err == nil {
		t.Fatal("expected an error when an encrypted webhook secret has no key configured")
	}
}

// TestMigrateSecretsKeepsDownstreamLabel is the regression for the
// start-up pass blanking a Downstream's label when it encrypted the API key.
func TestMigrateSecretsKeepsDownstreamLabel(t *testing.T) {
	sqlDB, q := secretsTestDB(t)
	ctx := context.Background()
	id, err := q.CreateDownstream(ctx, db.CreateDownstreamParams{Url: "http://ds.test", ApiKey: "k", Label: "county"})
	if err != nil {
		t.Fatal(err)
	}

	if err := migrateSecrets(ctx, q, sqlDB, testEncKey); err != nil {
		t.Fatalf("migrateSecrets: %v", err)
	}

	row, err := q.GetDownstream(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if row.Label != "county" {
		t.Errorf("label = %q, want %q", row.Label, "county")
	}
	if !auth.IsEncrypted(row.ApiKey) {
		t.Errorf("api key not encrypted: %q", row.ApiKey)
	}
}

func TestMigrateSecretsEncryptsEverySensitiveSetting(t *testing.T) {
	sqlDB, q := secretsTestDB(t)
	ctx := context.Background()
	// A second sensitive setting, sorting after jwtSecret, exists only here.
	const later = "zzTestSecret"
	admin.SensitiveSettingKeys[later] = true
	t.Cleanup(func() { delete(admin.SensitiveSettingKeys, later) })

	// An already-encrypted setting first must not stop the rest being sealed.
	enc, err := auth.EncryptString("a", testEncKey)
	if err != nil {
		t.Fatal(err)
	}
	if err := q.UpsertSetting(ctx, db.UpsertSettingParams{Key: "jwtSecret", Value: enc}); err != nil {
		t.Fatal(err)
	}
	if err := q.UpsertSetting(ctx, db.UpsertSettingParams{Key: later, Value: "plain"}); err != nil {
		t.Fatal(err)
	}

	if err := migrateSecrets(ctx, q, sqlDB, testEncKey); err != nil {
		t.Fatalf("migrateSecrets: %v", err)
	}
	row, err := q.GetSetting(ctx, later)
	if err != nil {
		t.Fatal(err)
	}
	if !auth.IsEncrypted(row.Value) {
		t.Errorf("%s left in plaintext: %q", later, row.Value)
	}
}

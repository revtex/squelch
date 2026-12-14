package secrets

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/revtex/squelch/internal/auth"
	"github.com/revtex/squelch/internal/db"
)

const key = "test-encryption-key"

func testQueries(t *testing.T) *db.Queries {
	t.Helper()
	sqlDB, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	return db.New(sqlDB)
}

func enc(t *testing.T, v, k string) string {
	t.Helper()
	out, err := auth.EncryptString(v, k)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func addSetting(t *testing.T, q *db.Queries, k, v string) {
	t.Helper()
	must(t, q.UpsertSetting(context.Background(), db.UpsertSettingParams{Key: k, Value: v}))
}

func addDownstream(t *testing.T, q *db.Queries, apiKey string) {
	t.Helper()
	_, err := q.CreateDownstream(context.Background(), db.CreateDownstreamParams{Url: "http://ds.test", ApiKey: apiKey})
	must(t, err)
}

func addInstance(t *testing.T, q *db.Queries, password string) {
	t.Helper()
	now := time.Now().Unix()
	_, err := q.CreateTRInstance(context.Background(), db.CreateTRInstanceParams{
		Label: "tr", InstanceID: "tr-1", BrokerUrl: "tcp://broker.test:1883", BaseTopic: "trunk_recorder",
		PasswordEnc: sql.NullString{String: password, Valid: password != ""},
		Enabled:     1, CreatedAt: now, UpdatedAt: now,
	})
	must(t, err)
}

func addWebhook(t *testing.T, q *db.Queries, secret string) {
	t.Helper()
	_, err := q.CreateWebhook(context.Background(), db.CreateWebhookParams{
		Url: "http://hook.test", Type: "generic", Secret: sql.NullString{String: secret, Valid: secret != ""},
	})
	must(t, err)
}

func TestReadableSecretsPass(t *testing.T) {
	q := testQueries(t)
	addSetting(t, q, "jwtSecret", enc(t, "s", key))
	addSetting(t, q, "branding", "Squelch")
	addDownstream(t, q, enc(t, "k", key))
	addInstance(t, q, enc(t, "p", key))
	addWebhook(t, q, enc(t, "w", key))
	if err := CheckReadable(context.Background(), q, key); err != nil {
		t.Fatalf("expected readable secrets to pass, got %v", err)
	}
}

func TestUnreadableSecretIsReported(t *testing.T) {
	// A value encrypted under a different key stands in for one written
	// by the pre-v3.0.0 derivation: same shape, undecryptable here.
	q := testQueries(t)
	addSetting(t, q, "jwtSecret", enc(t, "s", "a-different-key"))

	err := CheckReadable(context.Background(), q, key)
	if err == nil {
		t.Fatal("expected an error for an unreadable secret")
	}
	if !errors.Is(err, ErrUnreadable) {
		t.Errorf("error should wrap ErrUnreadable, got %v", err)
	}
	if !strings.Contains(err.Error(), "squelch-rekey") {
		t.Errorf("error must name the tool that fixes it, got: %v", err)
	}
	if !strings.Contains(err.Error(), "settings.jwtSecret") {
		t.Errorf("error must name which secret failed, got: %v", err)
	}
}

// TestUnreadableWebhookSecretIsReported is the regression for webhook
// secrets being left out of the start-up check: a wrong key showed up
// only when a webhook was delivered.
func TestUnreadableWebhookSecretIsReported(t *testing.T) {
	q := testQueries(t)
	addWebhook(t, q, enc(t, "w", "a-different-key"))

	err := CheckReadable(context.Background(), q, key)
	if !errors.Is(err, ErrUnreadable) {
		t.Fatalf("expected ErrUnreadable, got %v", err)
	}
	if !strings.Contains(err.Error(), "webhook 1 secret") {
		t.Errorf("error must name the webhook, got: %v", err)
	}
	if strings.Contains(err.Error(), "enc::") {
		t.Errorf("error must not include the stored value, got: %v", err)
	}
}

func TestNoEncryptionKeySkipsCheck(t *testing.T) {
	// Plaintext at rest is a different problem, warned about elsewhere.
	q := testQueries(t)
	addSetting(t, q, "jwtSecret", "enc::not-really")
	if err := CheckReadable(context.Background(), q, ""); err != nil {
		t.Fatalf("expected no check without an encryption key, got %v", err)
	}
}

func TestPlaintextValuesAreNotFlagged(t *testing.T) {
	q := testQueries(t)
	addSetting(t, q, "branding", "Squelch")
	addDownstream(t, q, "plain-key")
	addInstance(t, q, "")
	addWebhook(t, q, "plain-secret")
	addWebhook(t, q, "")
	if err := CheckReadable(context.Background(), q, key); err != nil {
		t.Fatalf("plaintext values must not be flagged, got %v", err)
	}
}

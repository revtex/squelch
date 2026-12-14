package main

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	"github.com/revtex/squelch/internal/admin"
	"github.com/revtex/squelch/internal/auth"
	"github.com/revtex/squelch/internal/db"
)

// migrateSecrets handles the transition between encrypted and unencrypted states at startup.
//   - Key set + plaintext values → auto-encrypt
//   - Key removed + encrypted values → fail fast
//   - Key set + already encrypted → no-op (a value that will not decrypt is an error)
//
// It covers sensitive settings, Downstream API keys, Trunk Recorder broker
// passwords and Webhook secrets. A new secret-bearing column belongs here
// and in secrets.CheckReadable.
func migrateSecrets(ctx context.Context, queries *db.Queries, sqlDB *sql.DB, encryptionKey string) error {
	rows, err := loadSecretRows(ctx, queries)
	if err != nil {
		return err
	}
	if encryptionKey == "" {
		return rows.refuseEncrypted()
	}
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	s := &sealer{ctx: ctx, q: queries.WithTx(tx), key: encryptionKey}
	if err := s.sealAll(rows); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	if s.migrated > 0 {
		slog.Info("secrets: encryption migration complete", "migrated", s.migrated)
	}
	return nil
}

// secretRows holds every row that can carry a secret.
type secretRows struct {
	settings    []db.Setting
	downstreams []db.Downstream
	instances   []db.TrInstance
	webhooks    []db.Webhook
}

func loadSecretRows(ctx context.Context, q *db.Queries) (secretRows, error) {
	var r secretRows
	var err error
	if r.settings, err = q.ListSettings(ctx); err != nil {
		return r, fmt.Errorf("list settings: %w", err)
	}
	if r.downstreams, err = q.ListDownstreams(ctx); err != nil {
		return r, fmt.Errorf("list downstreams: %w", err)
	}
	if r.instances, err = q.ListTRInstances(ctx); err != nil {
		return r, fmt.Errorf("list tr instances: %w", err)
	}
	if r.webhooks, err = q.ListWebhooks(ctx); err != nil {
		return r, fmt.Errorf("list webhooks: %w", err)
	}
	return r, nil
}

const noKeyHint = "is encrypted but no encryption key is configured — set --encryption-key or SQUELCH_ENCRYPTION_KEY"

// refuseEncrypted fails when a stored secret is encrypted but no key is
// configured, and otherwise warns that secrets are stored in plaintext.
func (r secretRows) refuseEncrypted() error {
	if where := r.firstEncrypted(); where != "" {
		return fmt.Errorf("%s %s", where, noKeyHint)
	}
	slog.Warn("no encryption key configured — secrets stored unencrypted in database",
		"impact", "JWT signing secret, downstream API keys and webhook secrets are stored in plaintext; anyone with read access to the SQLite file can forge admin tokens",
		"fix", "set SQUELCH_ENCRYPTION_KEY (or --encryption-key) to a 32-byte random value; see docs/deployment-guide.md#keeping-secrets-safe")
	return nil
}

// firstEncrypted names the first stored secret that is encrypted, or "".
func (r secretRows) firstEncrypted() string {
	for _, s := range r.settings {
		if admin.SensitiveSettingKeys[s.Key] && auth.IsEncrypted(s.Value) {
			return fmt.Sprintf("setting %q", s.Key)
		}
	}
	for _, ds := range r.downstreams {
		if auth.IsEncrypted(ds.ApiKey) {
			return fmt.Sprintf("downstream %d API key", ds.ID)
		}
	}
	for _, in := range r.instances {
		if auth.IsEncrypted(in.PasswordEnc.String) {
			return fmt.Sprintf("trunk recorder instance %d password", in.ID)
		}
	}
	for _, wh := range r.webhooks {
		if auth.IsEncrypted(wh.Secret.String) {
			return fmt.Sprintf("webhook %d secret", wh.ID)
		}
	}
	return ""
}

// sealer encrypts plaintext secrets inside one transaction.
type sealer struct {
	ctx      context.Context
	q        *db.Queries
	key      string
	migrated int
}

func (s *sealer) sealAll(r secretRows) error {
	steps := []func(secretRows) error{s.settings, s.downstreams, s.instances, s.webhooks}
	for _, step := range steps {
		if err := step(r); err != nil {
			return err
		}
	}
	return nil
}

// seal returns value encrypted, and whether it needs writing back. An
// empty value stays empty; an encrypted one must decrypt under the key.
func (s *sealer) seal(value string) (string, bool, error) {
	if value == "" {
		return "", false, nil
	}
	if auth.IsEncrypted(value) {
		if _, err := auth.DecryptString(value, s.key); err != nil {
			return "", false, fmt.Errorf("cannot decrypt with current key (wrong key?): %w", err)
		}
		return value, false, nil
	}
	sealed, err := auth.EncryptString(value, s.key)
	if err != nil {
		return "", false, fmt.Errorf("encrypt: %w", err)
	}
	return sealed, true, nil
}

func (s *sealer) settings(r secretRows) error {
	for _, st := range r.settings {
		if !admin.SensitiveSettingKeys[st.Key] {
			continue
		}
		sealed, changed, err := s.seal(st.Value)
		if err != nil {
			return fmt.Errorf("setting %q: %w", st.Key, err)
		}
		if !changed {
			continue
		}
		if err := s.q.UpsertSetting(s.ctx, db.UpsertSettingParams{Key: st.Key, Value: sealed}); err != nil {
			return fmt.Errorf("update setting %q: %w", st.Key, err)
		}
		s.done("setting", "key", st.Key)
	}
	return nil
}

func (s *sealer) downstreams(r secretRows) error {
	for _, ds := range r.downstreams {
		sealed, changed, err := s.seal(ds.ApiKey)
		if err != nil {
			return fmt.Errorf("downstream %d API key: %w", ds.ID, err)
		}
		if !changed {
			continue
		}
		if err := s.q.UpdateDownstream(s.ctx, db.UpdateDownstreamParams{
			ID: ds.ID, Url: ds.Url, ApiKey: sealed, SystemsJson: ds.SystemsJson,
			Disabled: ds.Disabled, Order: ds.Order, Label: ds.Label,
		}); err != nil {
			return fmt.Errorf("update downstream %d: %w", ds.ID, err)
		}
		s.done("downstream API key", "id", ds.ID)
	}
	return nil
}

func (s *sealer) instances(r secretRows) error {
	for _, in := range r.instances {
		sealed, changed, err := s.seal(in.PasswordEnc.String)
		if err != nil {
			return fmt.Errorf("trunk recorder instance %d password: %w", in.ID, err)
		}
		if !changed {
			continue
		}
		if err := s.q.UpdateTRInstancePassword(s.ctx, db.UpdateTRInstancePasswordParams{
			ID: in.ID, PasswordEnc: sql.NullString{String: sealed, Valid: true}, UpdatedAt: time.Now().Unix(),
		}); err != nil {
			return fmt.Errorf("update trunk recorder instance %d password: %w", in.ID, err)
		}
		s.done("trunk recorder broker password", "id", in.ID)
	}
	return nil
}

func (s *sealer) webhooks(r secretRows) error {
	for _, wh := range r.webhooks {
		sealed, changed, err := s.seal(wh.Secret.String)
		if err != nil {
			return fmt.Errorf("webhook %d secret: %w", wh.ID, err)
		}
		if !changed {
			continue
		}
		if err := s.q.UpdateWebhook(s.ctx, db.UpdateWebhookParams{
			ID: wh.ID, Url: wh.Url, Type: wh.Type, Secret: sql.NullString{String: sealed, Valid: true},
			SystemsJson: wh.SystemsJson, Disabled: wh.Disabled, Order: wh.Order, Label: wh.Label,
		}); err != nil {
			return fmt.Errorf("update webhook %d: %w", wh.ID, err)
		}
		s.done("webhook secret", "id", wh.ID)
	}
	return nil
}

// done counts one encrypted secret and logs which.
func (s *sealer) done(what, attr string, value any) {
	s.migrated++
	slog.Info("secrets: encrypted "+what, attr, value)
}

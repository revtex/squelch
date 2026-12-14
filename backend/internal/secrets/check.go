// Package secrets verifies that the secrets stored in the database can
// still be read with the configured encryption key.
//
// This exists because of the v3.0.0 key-derivation change. It does not
// migrate anything — squelch-rekey (backend/cmd/rekey) does that, on
// purpose and with a backup. All this does is refuse to start when the
// migration has not been run, so the operator gets one clear sentence
// instead of a scattering of decrypt failures at call time: a broken
// downstream push, a Trunk Recorder instance that will not connect, an
// admin page showing "enc::..." where a secret should be.
package secrets

import (
	"context"
	"errors"
	"fmt"

	"github.com/revtex/squelch/internal/auth"
	"github.com/revtex/squelch/internal/db"
)

// ErrUnreadable is returned when a stored secret cannot be decrypted.
var ErrUnreadable = errors.New("stored secrets cannot be decrypted")

// Queries is the subset of *db.Queries this check needs.
type Queries interface {
	ListSettings(ctx context.Context) ([]db.Setting, error)
	ListDownstreams(ctx context.Context) ([]db.Downstream, error)
	ListTRInstances(ctx context.Context) ([]db.TrInstance, error)
	ListWebhooks(ctx context.Context) ([]db.Webhook, error)
}

// CheckReadable reports an error if any stored "enc::" value fails to
// decrypt under encryptionKey.
//
// With no encryption key configured there is nothing to check: secrets
// are stored in plaintext, which the server already warns about
// elsewhere.
func CheckReadable(ctx context.Context, q Queries, encryptionKey string) error {
	if encryptionKey == "" {
		return nil
	}
	c := &checker{key: encryptionKey}
	for _, source := range []func(context.Context, Queries) error{
		c.settings, c.downstreams, c.instances, c.webhooks,
	} {
		if err := source(ctx, q); err != nil {
			return err
		}
	}
	if len(c.unreadable) == 0 {
		return nil
	}
	return fmt.Errorf("%w: %v\n\n"+
		"The secrets encryption scheme changed in v3.0.0. Secrets written by an\n"+
		"earlier version have to be re-encrypted once, with the server stopped:\n\n"+
		"    squelch-rekey -db <path to squelch.db>            # report only\n"+
		"    squelch-rekey -db <path to squelch.db> -apply     # re-encrypt\n\n"+
		"It takes a backup before writing. If you are not upgrading, then\n"+
		"SQUELCH_ENCRYPTION_KEY does not match the one these secrets were\n"+
		"written with — check that before running anything", ErrUnreadable, c.unreadable)
}

// checker collects where each unreadable secret lives.
type checker struct {
	key        string
	unreadable []string
}

// note records the secret at where when value will not decrypt.
func (c *checker) note(value, where string) {
	if !readable(value, c.key) {
		c.unreadable = append(c.unreadable, where)
	}
}

func (c *checker) settings(ctx context.Context, q Queries) error {
	rows, err := q.ListSettings(ctx)
	if err != nil {
		return fmt.Errorf("list settings: %w", err)
	}
	for _, s := range rows {
		c.note(s.Value, "settings."+s.Key)
	}
	return nil
}

func (c *checker) downstreams(ctx context.Context, q Queries) error {
	rows, err := q.ListDownstreams(ctx)
	if err != nil {
		return fmt.Errorf("list downstreams: %w", err)
	}
	for _, d := range rows {
		c.note(d.ApiKey, fmt.Sprintf("downstream %d api key", d.ID))
	}
	return nil
}

func (c *checker) instances(ctx context.Context, q Queries) error {
	rows, err := q.ListTRInstances(ctx)
	if err != nil {
		return fmt.Errorf("list tr instances: %w", err)
	}
	for _, i := range rows {
		c.note(i.PasswordEnc.String, fmt.Sprintf("trunk recorder instance %d password", i.ID))
	}
	return nil
}

func (c *checker) webhooks(ctx context.Context, q Queries) error {
	rows, err := q.ListWebhooks(ctx)
	if err != nil {
		return fmt.Errorf("list webhooks: %w", err)
	}
	for _, w := range rows {
		c.note(w.Secret.String, fmt.Sprintf("webhook %d secret", w.ID))
	}
	return nil
}

// readable reports whether value is either not encrypted at all or
// decrypts cleanly under encryptionKey.
func readable(value, encryptionKey string) bool {
	if !auth.IsEncrypted(value) {
		return true
	}
	_, err := auth.DecryptString(value, encryptionKey)
	return err == nil
}

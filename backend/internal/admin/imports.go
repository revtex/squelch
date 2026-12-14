package admin

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/revtex/squelch/internal/auth"
	"github.com/revtex/squelch/internal/db"
)

// importAPIKey, importDownstream, and importWebhook are the flat shape a
// backup carries (plain string/null instead of {String,Valid} blobs).
// Unmarshalling directly into the db.* structs would fail for any non-null
// nullable field because sql.NullString has no JSON unmarshaler.
type importAPIKey struct {
	ID            int64   `json:"id"`
	Key           string  `json:"key"`
	Ident         *string `json:"ident"`
	Disabled      int64   `json:"disabled"`
	SystemsJson   *string `json:"systems_json"`
	CallRateLimit *int64  `json:"call_rate_limit"`
	Order         int64   `json:"order"`
}

type importDownstream struct {
	ID          int64   `json:"id"`
	Url         string  `json:"url"`
	ApiKey      string  `json:"api_key"`
	SystemsJson *string `json:"systems_json"`
	Disabled    int64   `json:"disabled"`
	Order       int64   `json:"order"`
	Label       string  `json:"label"`
}

type importWebhook struct {
	ID          int64   `json:"id"`
	Url         string  `json:"url"`
	Type        string  `json:"type"`
	Secret      *string `json:"secret"`
	SystemsJson *string `json:"systems_json"`
	Disabled    int64   `json:"disabled"`
	Order       int64   `json:"order"`
	Label       string  `json:"label"`
}

// RestoreResult says what a restore did.
type RestoreResult struct {
	OK      bool   `json:"ok"`
	Mode    string `json:"mode"`
	Created int    `json:"created"`
	Updated int    `json:"updated"`
	Removed int    `json:"removed"`
	// Snapshot is where the previous configuration was saved, or "" when
	// the server has no database file to keep it beside.
	Snapshot string `json:"snapshot"`
} // @name RestoreResult

// restoredPassword gives a user restored from a backup a password nobody
// knows: backups carry no password hashes, so an admin sets one under
// Users before that person can sign in.
func restoredPassword() (string, error) {
	var b [24]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("random password: %w", err)
	}
	return auth.HashPassword(hex.EncodeToString(b[:]))
}

// ImportConfig restores a configuration backup in one transaction. Merge
// adds what is missing and updates what matches, by the natural keys that
// survive a move between databases (system number, talkgroup number,
// label, username, key, directory, URL); Replace also deletes what the
// file does not carry, table by table, leaving out tables the file has no
// entry for. The previous configuration is saved beside the database
// first. Settings are only ever upserted.
func (o *Operations) ImportConfig(ctx context.Context, params json.RawMessage, callerID int64) (any, error) {
	f, err := o.readRestore(params)
	if err != nil {
		return nil, err
	}
	prep, err := o.prepareRestore(ctx, f)
	if err != nil {
		return nil, err
	}
	res := RestoreResult{OK: true, Mode: f.Mode, Snapshot: prep.snapshot, Updated: prep.updated}
	if err := o.applyRestore(ctx, newRestore(o.Queries, f, callerID, time.Now().Unix()), &res); err != nil {
		return nil, err
	}
	o.reloadAfterRestore(ctx, f, prep.brokers)
	o.announceRestore(ctx, callerID, res)
	return res, nil
}

// readRestore parses the file and refuses one this server cannot restore.
func (o *Operations) readRestore(params json.RawMessage) (backupFile, error) {
	f, err := parseBackup(params)
	if err != nil {
		slog.Warn("restore: failed to parse backup", "error", err)
		return f, err
	}
	if err := o.checkBackupSecrets(f); err != nil {
		return f, err
	}
	if o.Deps.SQLDB == nil {
		return f, fmt.Errorf("transaction support not available")
	}
	return f, nil
}

// restorePrep is what a restore gathers before it writes anything.
type restorePrep struct {
	// updated is the review's "differ" count, which a restore reports as updated: every
	// matched row is rewritten, but only these change.
	updated int
	// brokers are the Trunk Recorder brokers as they were, so the ones Replace removes can be
	// disconnected once the restore commits.
	brokers  []db.TrInstance
	snapshot string
}

func (o *Operations) prepareRestore(ctx context.Context, f backupFile) (restorePrep, error) {
	preview, err := o.previewBackup(ctx, f)
	if err != nil {
		return restorePrep{}, err
	}
	brokers, err := o.Queries.ListTRInstances(ctx)
	if err != nil {
		return restorePrep{}, fmt.Errorf("failed to list Trunk Recorder brokers: %w", err)
	}
	snapshot, err := o.writePreRestoreSnapshot(ctx)
	if err != nil {
		return restorePrep{}, fmt.Errorf("the previous configuration could not be saved first: %w", err)
	}
	return restorePrep{updated: preview.changed(), brokers: brokers, snapshot: snapshot}, nil
}

// applyRestore writes the file, and for Replace removes what it lacks, in one transaction.
func (o *Operations) applyRestore(ctx context.Context, r *restore, res *RestoreResult) error {
	tx, err := o.Deps.SQLDB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("database error: %w", err)
	}
	defer tx.Rollback()
	r.q, r.res = o.Queries.WithTx(tx), res
	if err := r.write(ctx); err != nil {
		return err
	}
	if r.f.Mode == RestoreReplace {
		if res.Removed, err = r.removeAbsent(ctx); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit restore: %w", err)
	}
	return nil
}

// reloadAfterRestore hot-reloads the services whose live state comes from the rows or
// settings just rewritten; otherwise transcription, forwarding and the folder monitors keep
// their pre-restore configuration until a restart.
func (o *Operations) reloadAfterRestore(ctx context.Context, f backupFile, brokersBefore []db.TrInstance) {
	replace := f.Mode == RestoreReplace
	if o.Deps.TranscriberReload != nil && len(f.Settings) > 0 {
		o.reloadTranscriber(ctx)
	}
	if o.Deps.DirMonitorReload != nil && (f.DirMonitors != nil || replace) {
		o.Deps.DirMonitorReload.Reload()
	}
	if o.Deps.DownstreamReload != nil && (f.Downstreams != nil || replace) {
		o.Deps.DownstreamReload.Reload()
	}
	if f.TRInstances != nil {
		o.syncTRInstances(ctx, brokersBefore)
	}
}

func (o *Operations) reloadTranscriber(ctx context.Context) {
	value := func(key string) string { s, _ := o.Queries.GetSetting(ctx, key); return s.Value }
	enabled := value("transcriptionEnabled") == "true"
	ok := o.Deps.TranscriberReload.Reload(enabled, value("transcriptionUrl"), value("transcriptionModel"),
		value("transcriptionLanguage"), value("transcriptionDiarize") == "true")
	o.Deps.WhisperAvailable = ok && enabled
}

// announceRestore tells the admin pages and listeners, and writes the audit line.
func (o *Operations) announceRestore(ctx context.Context, callerID int64, res RestoreResult) {
	for _, topic := range []string{
		"groups.updated", "tags.updated", "systems.updated", "talkgroups.updated", "units.updated", "users.updated",
		"apikeys.updated", "dirmonitors.updated", "downstreams.updated", "webhooks.updated", "trinstances.updated",
	} {
		o.broadcastAdminEvent(topic, nil)
	}
	o.enforcePublicAccess(ctx)
	o.broadcastCFG(ctx)
	saved := ""
	if res.Snapshot != "" {
		saved = "; the previous configuration is at " + res.Snapshot
	}
	o.audit(ctx, fmt.Sprintf("admin: configuration restored (%s) by %s: %d added, %d updated, %d removed%s",
		res.Mode, o.callerName(ctx, callerID), res.Created, res.Updated, res.Removed, saved))
	slog.Info("restore: configuration restored", "by", callerID, "mode", res.Mode,
		"created", res.Created, "updated", res.Updated, "removed", res.Removed, "snapshot", res.Snapshot)
}

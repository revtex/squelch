package admin

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"strings"

	"github.com/revtex/squelch/internal/db"
)

// userRows matches users by username. Backups carry no passwords, so a user the file adds
// gets one nobody knows and needs an admin to set it. The primary admin (id 1) and the
// caller are kept as they are.
func (r *restore) userRows(ctx context.Context) error {
	r.kept("users", r.callerID)
	r.kept("users", 1)
	for _, u := range r.f.Users {
		u.Username = strings.TrimSpace(u.Username)
		if u.Username == "" {
			continue
		}
		if err := r.user(ctx, u); err != nil {
			return err
		}
	}
	return nil
}

func (r *restore) user(ctx context.Context, u db.User) error {
	existing, err := r.q.GetUserByUsername(ctx, u.Username)
	if err != nil {
		return r.createUser(ctx, u)
	}
	r.kept("users", existing.ID)
	if existing.ID == 1 || existing.ID == r.callerID {
		return nil
	}
	if err := r.q.UpdateUser(ctx, db.UpdateUserParams{ID: existing.ID, Username: existing.Username, Role: u.Role,
		Disabled: u.Disabled, SystemsJson: u.SystemsJson, Expiration: u.Expiration, Limit: u.Limit, UpdatedAt: r.now,
	}); err != nil {
		return fmt.Errorf("failed to update user %q: %w", u.Username, err)
	}
	return nil
}

func (r *restore) createUser(ctx context.Context, u db.User) error {
	hash, err := restoredPassword()
	if err != nil {
		return err
	}
	id, err := r.q.CreateUser(ctx, db.CreateUserParams{Username: u.Username, PasswordHash: hash, Role: u.Role,
		Disabled: u.Disabled, SystemsJson: u.SystemsJson, Expiration: u.Expiration, Limit: u.Limit,
		PasswordNeedChange: 1, CreatedAt: r.now, UpdatedAt: r.now})
	if err != nil {
		return fmt.Errorf("failed to restore user %q: %w", u.Username, err)
	}
	r.kept("users", id)
	r.res.Created++
	return nil
}

// apiKeyRows matches API keys by the key itself, with the System IDs in their scope remapped.
func (r *restore) apiKeyRows(ctx context.Context) error {
	for _, k := range r.f.APIKeys {
		if err := r.apiKey(ctx, k); err != nil {
			return err
		}
	}
	return nil
}

func (r *restore) apiKey(ctx context.Context, k importAPIKey) error {
	systems := ptrToNullStr(remapSystemsJSON(k.SystemsJson, r.systems))
	existing, err := r.q.GetAPIKeyByKey(ctx, k.Key)
	if err != nil {
		id, cerr := r.q.CreateAPIKey(ctx, db.CreateAPIKeyParams{Key: k.Key, Ident: ptrToNullStr(k.Ident),
			Disabled: k.Disabled, SystemsJson: systems, CallRateLimit: ptrToNullInt(k.CallRateLimit), Order: k.Order,
			CreatedAt: r.now})
		if cerr != nil {
			return fmt.Errorf("failed to restore api keys: %w", cerr)
		}
		r.kept("apiKeys", id)
		r.res.Created++
		return nil
	}
	if err := r.q.UpdateAPIKey(ctx, db.UpdateAPIKeyParams{ID: existing.ID, Key: k.Key, Ident: ptrToNullStr(k.Ident),
		Disabled: k.Disabled, SystemsJson: systems, CallRateLimit: ptrToNullInt(k.CallRateLimit), Order: k.Order,
	}); err != nil {
		return fmt.Errorf("failed to update api key: %w", err)
	}
	r.kept("apiKeys", existing.ID)
	return nil
}

// monitorRows matches folder monitors by directory, with their System and Talkgroup
// remapped; a link to a row the file lacks is dropped.
func (r *restore) monitorRows(ctx context.Context) error {
	live, err := r.q.ListDirMonitors(ctx)
	if err != nil {
		return fmt.Errorf("failed to list dirmonitors: %w", err)
	}
	byDir := make(map[string]int64, len(live))
	for _, m := range live {
		byDir[m.Directory] = m.ID
	}
	for _, d := range r.f.DirMonitors {
		d.SystemID = r.monitorSystem(d)
		d.TalkgroupID = remapped(d.TalkgroupID, r.talkgroups)
		if err := r.monitor(ctx, d, byDir); err != nil {
			return err
		}
	}
	return nil
}

func (r *restore) monitorSystem(d db.Dirmonitor) sql.NullInt64 {
	system := remapped(d.SystemID, r.systems)
	if d.SystemID.Valid && !system.Valid {
		slog.Warn("restore: dirmonitor system not in file; dropping the link", "directory", d.Directory, "system_id", d.SystemID.Int64)
	}
	return system
}

func (r *restore) monitor(ctx context.Context, d db.Dirmonitor, byDir map[string]int64) error {
	if id, ok := byDir[d.Directory]; ok {
		if err := r.q.UpdateDirMonitor(ctx, db.UpdateDirMonitorParams{ID: id, Directory: d.Directory, Type: d.Type,
			Mask: d.Mask, Extension: d.Extension, Frequency: d.Frequency, Delay: d.Delay, DeleteAfter: d.DeleteAfter,
			UsePolling: d.UsePolling, Disabled: d.Disabled, SystemID: d.SystemID, TalkgroupID: d.TalkgroupID, Order: d.Order,
		}); err != nil {
			return fmt.Errorf("failed to update dirmonitor %q: %w", d.Directory, err)
		}
		r.kept("dirmonitors", id)
		return nil
	}
	id, err := r.q.CreateDirMonitor(ctx, db.CreateDirMonitorParams{Directory: d.Directory, Type: d.Type, Mask: d.Mask,
		Extension: d.Extension, Frequency: d.Frequency, Delay: d.Delay, DeleteAfter: d.DeleteAfter,
		UsePolling: d.UsePolling, Disabled: d.Disabled, SystemID: d.SystemID, TalkgroupID: d.TalkgroupID, Order: d.Order})
	if err != nil {
		return fmt.Errorf("failed to restore dirmonitors: %w", err)
	}
	r.kept("dirmonitors", id)
	r.res.Created++
	return nil
}

// downstreamRows matches Downstreams by URL; one with an invalid URL is skipped.
func (r *restore) downstreamRows(ctx context.Context) error {
	live, err := r.q.ListDownstreams(ctx)
	if err != nil {
		return fmt.Errorf("failed to list downstreams: %w", err)
	}
	byURL := make(map[string]int64, len(live))
	for _, d := range live {
		byURL[d.Url] = d.ID
	}
	for _, d := range r.f.Downstreams {
		if !validHTTPURL(d.Url) {
			slog.Warn("restore: skipping downstream with invalid URL", "url", d.Url)
			continue
		}
		if err := r.downstream(ctx, d, byURL); err != nil {
			return err
		}
	}
	return nil
}

func (r *restore) downstream(ctx context.Context, d importDownstream, byURL map[string]int64) error {
	systems := ptrToNullStr(remapSystemsJSON(d.SystemsJson, r.systems))
	if id, ok := byURL[d.Url]; ok {
		if err := r.q.UpdateDownstream(ctx, db.UpdateDownstreamParams{ID: id, Url: d.Url, ApiKey: d.ApiKey,
			SystemsJson: systems, Disabled: d.Disabled, Order: d.Order, Label: d.Label}); err != nil {
			return fmt.Errorf("failed to update downstream %q: %w", d.Url, err)
		}
		r.kept("downstreams", id)
		return nil
	}
	id, err := r.q.CreateDownstream(ctx, db.CreateDownstreamParams{Url: d.Url, ApiKey: d.ApiKey, SystemsJson: systems,
		Disabled: d.Disabled, Order: d.Order, Label: d.Label})
	if err != nil {
		return fmt.Errorf("failed to restore downstreams: %w", err)
	}
	r.kept("downstreams", id)
	r.res.Created++
	return nil
}

// webhookRows matches Webhooks by type and URL; one with an invalid URL is skipped.
func (r *restore) webhookRows(ctx context.Context) error {
	live, err := r.q.ListWebhooks(ctx)
	if err != nil {
		return fmt.Errorf("failed to list webhooks: %w", err)
	}
	byKey := make(map[string]int64, len(live))
	for _, w := range live {
		byKey[w.Type+"|"+w.Url] = w.ID
	}
	for _, w := range r.f.Webhooks {
		if !validHTTPURL(w.Url) {
			slog.Warn("restore: skipping webhook with invalid URL", "url", w.Url)
			continue
		}
		if err := r.webhook(ctx, w, byKey); err != nil {
			return err
		}
	}
	return nil
}

func (r *restore) webhook(ctx context.Context, w importWebhook, byKey map[string]int64) error {
	systems := ptrToNullStr(remapSystemsJSON(w.SystemsJson, r.systems))
	if id, ok := byKey[w.Type+"|"+w.Url]; ok {
		if err := r.q.UpdateWebhook(ctx, db.UpdateWebhookParams{ID: id, Url: w.Url, Type: w.Type,
			Secret: ptrToNullStr(w.Secret), SystemsJson: systems, Disabled: w.Disabled, Order: w.Order, Label: w.Label,
		}); err != nil {
			return fmt.Errorf("failed to update webhook %q: %w", w.Url, err)
		}
		r.kept("webhooks", id)
		return nil
	}
	id, err := r.q.CreateWebhook(ctx, db.CreateWebhookParams{Url: w.Url, Type: w.Type, Secret: ptrToNullStr(w.Secret),
		SystemsJson: systems, Disabled: w.Disabled, Order: w.Order, Label: w.Label})
	if err != nil {
		return fmt.Errorf("failed to restore webhooks: %w", err)
	}
	r.kept("webhooks", id)
	r.res.Created++
	return nil
}

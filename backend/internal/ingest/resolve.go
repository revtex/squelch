package ingest

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"github.com/revtex/squelch/internal/db"
)

// resolveSystem finds the Call's System, or creates it when autoPopulateSystems is on.
func (r *run) resolveSystem(ctx context.Context) (Outcome, error) {
	c := r.call
	system, err := r.deps.Queries.GetSystemBySystemID(ctx, c.SystemID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return Accepted, fmt.Errorf("query system %d: %w", c.SystemID, err)
	}
	if c.MayUseSystem != nil && !c.MayUseSystem(err == nil, system.ID) {
		slog.Warn("ingest: system outside the uploader's scope", "via", c.Via, "system_id", c.SystemID)
		return Forbidden, nil
	}
	if err == nil {
		r.system = system
		return Accepted, nil
	}
	if r.setting(ctx, "autoPopulateSystems") != "true" {
		return SystemNotFound, nil
	}
	return Accepted, r.createSystem(ctx)
}

// createSystem adds the Call's System, labelled SystemLabel or else its ID, with Talkgroup
// auto-creation on.
func (r *run) createSystem(ctx context.Context) error {
	c := r.call
	label := c.SystemLabel
	if label == "" {
		label = strconv.FormatInt(c.SystemID, 10)
	}
	id, err := r.deps.Queries.CreateSystem(ctx, db.CreateSystemParams{
		SystemID: c.SystemID, Label: label, AutoPopulateTalkgroups: 1,
	})
	if err != nil {
		return fmt.Errorf("auto-create system %d: %w", c.SystemID, err)
	}
	r.log("ingest: auto-populated system", "system_id", c.SystemID, "label", label, "db_id", id)
	r.system = db.System{ID: id, SystemID: c.SystemID, Label: label, AutoPopulateTalkgroups: 1}
	r.deps.Hub.BroadcastCFG(ctx)
	return nil
}

// resolveTalkgroup finds the Call's Talkgroup and fills its empty fields from the Call, or
// creates it when the System auto-creates Talkgroups.
func (r *run) resolveTalkgroup(ctx context.Context) (Outcome, error) {
	c := r.call
	tg, err := r.deps.Queries.GetTalkgroupBySystemAndTGID(ctx, db.GetTalkgroupBySystemAndTGIDParams{
		SystemID: r.system.ID, TalkgroupID: c.TalkgroupID,
	})
	switch {
	case err == nil:
		r.talkgroup = tg
		r.backfill(ctx)
		return Accepted, nil
	case !errors.Is(err, sql.ErrNoRows):
		return Accepted, fmt.Errorf("query talkgroup %d: %w", c.TalkgroupID, err)
	case r.system.AutoPopulateTalkgroups == 0:
		return TalkgroupNotFound, nil
	}
	return Accepted, r.createTalkgroup(ctx)
}

// createTalkgroup adds the Call's Talkgroup with what the Recorder said about it.
func (r *run) createTalkgroup(ctx context.Context) error {
	c, q := r.call, r.deps.Queries
	p := db.CreateTalkgroupParams{SystemID: r.system.ID, TalkgroupID: c.TalkgroupID,
		Label: nullString(c.Talkgroup.Label), Name: nullString(c.Talkgroup.Name)}
	if c.Talkgroup.Group != "" {
		p.GroupID = ResolveGroupID(ctx, q, c.Talkgroup.Group)
	}
	if c.Talkgroup.Tag != "" {
		p.TagID = ResolveTagID(ctx, q, c.Talkgroup.Tag)
	}
	id, err := q.CreateTalkgroup(ctx, p)
	if err != nil {
		return fmt.Errorf("auto-create talkgroup %d: %w", c.TalkgroupID, err)
	}
	r.log("ingest: auto-populated talkgroup",
		"system_id", r.system.SystemID, "talkgroup_id", c.TalkgroupID, "label", p.Label.String, "db_id", id)
	r.talkgroup = db.Talkgroup{ID: id, SystemID: r.system.ID, TalkgroupID: c.TalkgroupID,
		Label: p.Label, Name: p.Name, GroupID: p.GroupID, TagID: p.TagID}
	r.deps.Hub.BroadcastCFG(ctx)
	return nil
}

// backfill fills the Talkgroup's empty label, name, group and tag from the Call and saves it.
// A failed save is logged; the Call goes ahead.
func (r *run) backfill(ctx context.Context) {
	tg, info, q := &r.talkgroup, r.call.Talkgroup, r.deps.Queries
	if !needsBackfill(*tg, info) {
		return
	}
	if !tg.Label.Valid && info.Label != "" {
		tg.Label = nullString(info.Label)
	}
	if !tg.Name.Valid && info.Name != "" {
		tg.Name = nullString(info.Name)
	}
	if !tg.GroupID.Valid && info.Group != "" {
		tg.GroupID = ResolveGroupID(ctx, q, info.Group)
	}
	if !tg.TagID.Valid && info.Tag != "" {
		tg.TagID = ResolveTagID(ctx, q, info.Tag)
	}
	r.saveTalkgroup(ctx)
}

func (r *run) saveTalkgroup(ctx context.Context) {
	tg := r.talkgroup
	if err := r.deps.Queries.UpdateTalkgroup(ctx, db.UpdateTalkgroupParams{
		ID: tg.ID, TalkgroupID: tg.TalkgroupID, Label: tg.Label, Name: tg.Name, Frequency: tg.Frequency,
		Led: tg.Led, GroupID: tg.GroupID, TagID: tg.TagID, Order: tg.Order,
	}); err != nil {
		slog.Warn("ingest: failed to backfill talkgroup", "via", r.call.Via, "talkgroup_id", tg.TalkgroupID, "error", err)
		return
	}
	r.log("ingest: backfilled talkgroup", "talkgroup_id", tg.TalkgroupID)
	r.deps.Hub.BroadcastCFG(ctx)
}

// needsBackfill reports whether the Call has a value for one of the Talkgroup's empty fields.
func needsBackfill(tg db.Talkgroup, info TalkgroupInfo) bool {
	return (!tg.Label.Valid && info.Label != "") || (!tg.Name.Valid && info.Name != "") ||
		(!tg.TagID.Valid && info.Tag != "") || (!tg.GroupID.Valid && info.Group != "")
}

// isBlacklisted reports whether talkgroupID is in a System's blacklist, a JSON array of IDs.
// A missing or unreadable list blacklists nothing.
func isBlacklisted(blacklistsJSON sql.NullString, talkgroupID int64) bool {
	if !blacklistsJSON.Valid || strings.TrimSpace(blacklistsJSON.String) == "" {
		return false
	}
	var ids []int64
	if err := json.Unmarshal([]byte(blacklistsJSON.String), &ids); err != nil {
		slog.Warn("ingest: failed to parse blacklists_json", "error", err)
		return false
	}
	for _, id := range ids {
		if id == talkgroupID {
			return true
		}
	}
	return false
}

// ResolveGroupID returns the ID of the Group labelled label, creating it when there is none.
// It returns an invalid value, and logs why, when the lookup or the insert fails.
func ResolveGroupID(ctx context.Context, q db.Querier, label string) sql.NullInt64 {
	g, err := q.GetGroupByLabel(ctx, label)
	if err == nil {
		return sql.NullInt64{Int64: g.ID, Valid: true}
	}
	return labelTable{"group", q.CreateGroup}.create(ctx, label, err)
}

// ResolveTagID returns the ID of the Tag labelled label, creating it when there is none.
// It returns an invalid value, and logs why, when the lookup or the insert fails.
func ResolveTagID(ctx context.Context, q db.Querier, label string) sql.NullInt64 {
	t, err := q.GetTagByLabel(ctx, label)
	if err == nil {
		return sql.NullInt64{Int64: t.ID, Valid: true}
	}
	return labelTable{"tag", q.CreateTag}.create(ctx, label, err)
}

// labelTable is the Groups or the Tags table: its name for the log and its insert.
type labelTable struct {
	kind   string
	insert func(context.Context, string) (int64, error)
}

// create adds label after its lookup found none (lookupErr is sql.ErrNoRows).
func (t labelTable) create(ctx context.Context, label string, lookupErr error) sql.NullInt64 {
	if !errors.Is(lookupErr, sql.ErrNoRows) {
		slog.Warn("ingest: failed to look up "+t.kind+" by label", "label", label, "error", lookupErr)
		return sql.NullInt64{}
	}
	id, err := t.insert(ctx, label)
	if err != nil {
		slog.Warn("ingest: failed to auto-create "+t.kind, "label", label, "error", err)
		return sql.NullInt64{}
	}
	slog.Info("ingest: auto-populated "+t.kind, "label", label, "db_id", id)
	return sql.NullInt64{Int64: id, Valid: true}
}

// nullString is s as a nullable column, NULL when empty.
func nullString(s string) sql.NullString {
	return sql.NullString{String: s, Valid: s != ""}
}

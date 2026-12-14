package admin

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"

	"github.com/revtex/squelch/internal/db"
)

// restore is one configuration restore inside its transaction: the file, the queries bound
// to the transaction, the result being counted, and for each table the old→new IDs (the file
// carries the source database's IDs) and the live rows the file matched, which Replace keeps.
type restore struct {
	q        *db.Queries
	f        backupFile
	callerID int64
	now      int64
	res      *RestoreResult

	groups, tags, systems, talkgroups map[int64]int64
	keep                              map[string]map[int64]bool
}

func newRestore(q *db.Queries, f backupFile, callerID, now int64) *restore {
	return &restore{q: q, f: f, callerID: callerID, now: now,
		groups: map[int64]int64{}, tags: map[int64]int64{}, systems: map[int64]int64{}, talkgroups: map[int64]int64{},
		keep: map[string]map[int64]bool{}}
}

// kept marks a live row of table as one the file carries.
func (r *restore) kept(table string, id int64) {
	if r.keep[table] == nil {
		r.keep[table] = map[int64]bool{}
	}
	r.keep[table][id] = true
}

// write restores every table in the file, in the order their links need: labels and Systems
// before the Talkgroups that point at them, Talkgroups before the folder monitors.
func (r *restore) write(ctx context.Context) error {
	steps := []func(context.Context) error{
		r.settings, r.labels, r.systemRows, r.talkgroupRows, r.unitRows,
		r.userRows, r.apiKeyRows, r.monitorRows, r.downstreamRows, r.webhookRows, r.brokers,
	}
	for _, step := range steps {
		if err := step(ctx); err != nil {
			return err
		}
	}
	return nil
}

// settings upserts the known keys; a restore never removes a setting.
func (r *restore) settings(ctx context.Context) error {
	for _, s := range r.f.Settings {
		if !allowedSettingKeys[s.Key] {
			slog.Warn("restore: skipping unknown setting key", "key", s.Key)
			continue
		}
		if err := r.q.UpsertSetting(ctx, db.UpsertSettingParams(s)); err != nil {
			return fmt.Errorf("failed to restore settings: %w", err)
		}
	}
	return nil
}

// labelKind is groups or tags: both are matched by label.
type labelKind struct {
	plural, singular string
	remap            map[int64]int64
	create           func(context.Context, string) (int64, error)
	find             func(context.Context, string) (int64, error)
}

func (r *restore) labels(ctx context.Context) error {
	groups := labelKind{plural: "groups", singular: "group", remap: r.groups, create: r.q.CreateGroup,
		find: func(ctx context.Context, l string) (int64, error) {
			g, err := r.q.GetGroupByLabel(ctx, l)
			return g.ID, err
		}}
	tags := labelKind{plural: "tags", singular: "tag", remap: r.tags, create: r.q.CreateTag,
		find: func(ctx context.Context, l string) (int64, error) {
			t, err := r.q.GetTagByLabel(ctx, l)
			return t.ID, err
		}}
	for _, g := range r.f.Groups {
		if err := r.label(ctx, groups, g.ID, g.Label); err != nil {
			return err
		}
	}
	for _, t := range r.f.Tags {
		if err := r.label(ctx, tags, t.ID, t.Label); err != nil {
			return err
		}
	}
	return nil
}

// label creates a group or tag, or finds the one with that label, and remaps fileID to it.
func (r *restore) label(ctx context.Context, kind labelKind, fileID int64, label string) error {
	id, err := kind.create(ctx, label)
	switch {
	case err == nil:
		r.res.Created++
	case !isUniqueViolation(err):
		return fmt.Errorf("failed to restore %s: %w", kind.plural, err)
	default:
		if id, err = kind.find(ctx, label); err != nil {
			return fmt.Errorf("failed to look up existing %s %q: %w", kind.singular, label, err)
		}
	}
	kind.remap[fileID] = id
	r.kept(kind.plural, id)
	return nil
}

// systemRows matches Systems by radio system number.
func (r *restore) systemRows(ctx context.Context) error {
	for _, s := range r.f.Systems {
		id, err := r.system(ctx, s)
		if err != nil {
			return err
		}
		r.systems[s.ID] = id
		r.kept("systems", id)
	}
	return nil
}

func (r *restore) system(ctx context.Context, s db.System) (int64, error) {
	id, err := r.q.CreateSystem(ctx, db.CreateSystemParams{SystemID: s.SystemID, Label: s.Label,
		AutoPopulateTalkgroups: s.AutoPopulateTalkgroups, BlacklistsJson: s.BlacklistsJson, Led: s.Led, Order: s.Order})
	if err == nil {
		r.res.Created++
		return id, nil
	}
	if !isUniqueViolation(err) {
		return 0, fmt.Errorf("failed to restore systems: %w", err)
	}
	existing, err := r.q.GetSystemBySystemID(ctx, s.SystemID)
	if err != nil {
		return 0, fmt.Errorf("failed to look up existing system %d: %w", s.SystemID, err)
	}
	if err := r.q.UpdateSystem(ctx, db.UpdateSystemParams{ID: existing.ID, SystemID: s.SystemID, Label: s.Label,
		AutoPopulateTalkgroups: s.AutoPopulateTalkgroups, BlacklistsJson: s.BlacklistsJson, Led: s.Led, Order: s.Order,
	}); err != nil {
		return 0, fmt.Errorf("failed to update system %d: %w", s.SystemID, err)
	}
	return existing.ID, nil
}

// remapped is id translated through remap, or NULL when the file's row it names is not here.
func remapped(id sql.NullInt64, remap map[int64]int64) sql.NullInt64 {
	if !id.Valid {
		return id
	}
	mapped, ok := remap[id.Int64]
	return sql.NullInt64{Int64: mapped, Valid: ok}
}

// talkgroupRows upserts each Talkgroup on its remapped System, with its group and tag
// remapped too; one on a System the file lacks is skipped.
func (r *restore) talkgroupRows(ctx context.Context) error {
	for _, tg := range r.f.Talkgroups {
		system, ok := r.systems[tg.SystemID]
		if !ok {
			slog.Warn("restore: skipping talkgroup with unknown system_id", "talkgroup_id", tg.TalkgroupID, "system_id", tg.SystemID)
			continue
		}
		if err := r.talkgroup(ctx, tg, system); err != nil {
			return err
		}
	}
	return nil
}

func (r *restore) talkgroup(ctx context.Context, tg db.Talkgroup, system int64) error {
	key := db.GetTalkgroupBySystemAndTGIDParams{SystemID: system, TalkgroupID: tg.TalkgroupID}
	_, lookupErr := r.q.GetTalkgroupBySystemAndTGID(ctx, key)
	if err := r.q.UpsertTalkgroup(ctx, db.UpsertTalkgroupParams{SystemID: system, TalkgroupID: tg.TalkgroupID,
		Label: tg.Label, Name: tg.Name, Frequency: tg.Frequency, Led: tg.Led,
		GroupID: remapped(tg.GroupID, r.groups), TagID: remapped(tg.TagID, r.tags), Order: tg.Order,
	}); err != nil {
		return fmt.Errorf("failed to restore talkgroups: %w", err)
	}
	row, err := r.q.GetTalkgroupBySystemAndTGID(ctx, key)
	if err != nil {
		return fmt.Errorf("failed to look up restored talkgroup (system=%d tg=%d): %w", system, tg.TalkgroupID, err)
	}
	if lookupErr != nil {
		r.res.Created++
	}
	r.talkgroups[tg.ID] = row.ID
	r.kept("talkgroups", row.ID)
	return nil
}

// unitRows matches Units by System and unit number; one on a System the file lacks is skipped.
func (r *restore) unitRows(ctx context.Context) error {
	for _, u := range r.f.Units {
		system, ok := r.systems[u.SystemID]
		if !ok {
			slog.Warn("restore: skipping unit with unknown system_id", "unit_id", u.UnitID, "system_id", u.SystemID)
			continue
		}
		if err := r.unit(ctx, u, system); err != nil {
			return err
		}
	}
	return nil
}

func (r *restore) unit(ctx context.Context, u db.Unit, system int64) error {
	existing, err := r.q.GetUnitBySystemAndUnitID(ctx, db.GetUnitBySystemAndUnitIDParams{SystemID: system, UnitID: u.UnitID})
	if err != nil {
		id, cerr := r.q.CreateUnit(ctx, db.CreateUnitParams{SystemID: system, UnitID: u.UnitID, Label: u.Label, Order: u.Order})
		if cerr != nil {
			return fmt.Errorf("failed to restore units: %w", cerr)
		}
		r.kept("units", id)
		r.res.Created++
		return nil
	}
	if err := r.q.UpdateUnit(ctx, db.UpdateUnitParams{ID: existing.ID, UnitID: u.UnitID, Label: u.Label, Order: u.Order}); err != nil {
		return fmt.Errorf("failed to update unit %d: %w", u.UnitID, err)
	}
	r.kept("units", existing.ID)
	return nil
}

// brokers restores the Trunk Recorder brokers, matched by label.
func (r *restore) brokers(ctx context.Context) error {
	keep, err := restoreTRInstances(ctx, r.q, r.f.TRInstances, r.now, r.res)
	r.keep["trInstances"] = keep
	return err
}

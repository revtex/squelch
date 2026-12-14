package admin

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/revtex/squelch/internal/db"
)

// pruning is how Replace clears one table: list the live rows, skip the ones to keep,
// delete the rest. weight counts a deleted row (a System also takes its Talkgroups and
// Units with it); nil counts one.
type pruning[T any] struct {
	table  string
	list   func(context.Context) ([]T, error)
	skip   func(T) bool
	del    func(context.Context, T) error
	weight func(T) int
}

func prune[T any](ctx context.Context, p pruning[T]) (int, error) {
	rows, err := p.list(ctx)
	if err != nil {
		return 0, fmt.Errorf("failed to list %s: %w", p.table, err)
	}
	removed := 0
	for _, row := range rows {
		if p.skip(row) {
			continue
		}
		if err := p.del(ctx, row); err != nil {
			return 0, err
		}
		removed++
		if p.weight != nil {
			removed += p.weight(row) - 1
		}
	}
	return removed, nil
}

// removeAbsent deletes, for each table the file carries, the live rows the file does not.
// Talkgroups and Units are pruned only when the file also lists Systems (otherwise none of
// its rows could be matched); groups and tags are unlinked from Talkgroups first; Systems go
// last so their cascades do not hide what the count reports; brokers after them.
func (r *restore) removeAbsent(ctx context.Context) (int, error) {
	removed := 0
	for _, s := range r.removals() {
		if !s.carried {
			continue
		}
		n, err := s.run(ctx)
		if err != nil {
			return 0, err
		}
		removed += n
	}
	return removed, nil
}

// removal is one table's prune, run only when the file carries that table.
type removal struct {
	carried bool
	run     func(context.Context) (int, error)
}

func (r *restore) removals() []removal {
	f := r.f
	return []removal{
		{f.Talkgroups != nil && f.Systems != nil, r.pruneTalkgroups},
		{f.Units != nil && f.Systems != nil, r.pruneUnits},
		{f.Groups != nil, r.pruneGroups},
		{f.Tags != nil, r.pruneTags},
		{f.Users != nil, r.pruneUsers},
		{f.APIKeys != nil, r.pruneAPIKeys},
		{f.DirMonitors != nil, r.pruneMonitors},
		{f.Downstreams != nil, r.pruneDownstreams},
		{f.Webhooks != nil, r.pruneWebhooks},
		{f.Systems != nil, r.pruneSystems},
		{f.TRInstances != nil, func(ctx context.Context) (int, error) { return removeAbsentTR(ctx, r.q, r.keep["trInstances"]) }},
	}
}

func (r *restore) pruneTalkgroups(ctx context.Context) (int, error) {
	return prune(ctx, pruning[db.Talkgroup]{table: "talkgroups", list: r.q.ListAllTalkgroups,
		skip: func(tg db.Talkgroup) bool { return r.keep["talkgroups"][tg.ID] || !r.keep["systems"][tg.SystemID] },
		del: func(ctx context.Context, tg db.Talkgroup) error {
			return wrapRemove(r.q.DeleteTalkgroup(ctx, tg.ID), "talkgroup %d", tg.TalkgroupID)
		}})
}

func (r *restore) pruneUnits(ctx context.Context) (int, error) {
	return prune(ctx, pruning[db.Unit]{table: "units", list: r.q.ListAllUnits,
		skip: func(u db.Unit) bool { return r.keep["units"][u.ID] || !r.keep["systems"][u.SystemID] },
		del: func(ctx context.Context, u db.Unit) error {
			return wrapRemove(r.q.DeleteUnit(ctx, u.ID), "unit %d", u.UnitID)
		}})
}

func (r *restore) pruneGroups(ctx context.Context) (int, error) {
	return prune(ctx, pruning[db.Group]{table: "groups", list: r.q.ListGroups,
		skip: func(g db.Group) bool { return r.keep["groups"][g.ID] },
		del: func(ctx context.Context, g db.Group) error {
			from := db.MoveTalkgroupsToGroupParams{FromGroup: sql.NullInt64{Int64: g.ID, Valid: true}}
			if err := r.q.MoveTalkgroupsToGroup(ctx, from); err != nil {
				return fmt.Errorf("failed to unlink group %q: %w", g.Label, err)
			}
			return wrapRemove(r.q.DeleteGroup(ctx, g.ID), "group %q", g.Label)
		}})
}

func (r *restore) pruneTags(ctx context.Context) (int, error) {
	return prune(ctx, pruning[db.Tag]{table: "tags", list: r.q.ListTags,
		skip: func(t db.Tag) bool { return r.keep["tags"][t.ID] },
		del: func(ctx context.Context, t db.Tag) error {
			from := db.MoveTalkgroupsToTagParams{FromTag: sql.NullInt64{Int64: t.ID, Valid: true}}
			if err := r.q.MoveTalkgroupsToTag(ctx, from); err != nil {
				return fmt.Errorf("failed to unlink tag %q: %w", t.Label, err)
			}
			return wrapRemove(r.q.DeleteTag(ctx, t.ID), "tag %q", t.Label)
		}})
}

func (r *restore) pruneUsers(ctx context.Context) (int, error) {
	return prune(ctx, pruning[db.User]{table: "users", list: r.q.ListUsers,
		skip: func(u db.User) bool { return r.keep["users"][u.ID] },
		del: func(ctx context.Context, u db.User) error {
			return wrapRemove(r.q.DeleteUser(ctx, u.ID), "user %q", u.Username)
		}})
}

func (r *restore) pruneAPIKeys(ctx context.Context) (int, error) {
	return prune(ctx, pruning[db.ApiKey]{table: "api keys", list: r.q.ListAPIKeys,
		skip: func(k db.ApiKey) bool { return r.keep["apiKeys"][k.ID] },
		del: func(ctx context.Context, k db.ApiKey) error {
			return wrapRemove(r.q.DeleteAPIKey(ctx, k.ID), "api key")
		}})
}

// pruneMonitors leaves a monitor linked to a System the file lacks: it goes with that System.
func (r *restore) pruneMonitors(ctx context.Context) (int, error) {
	return prune(ctx, pruning[db.Dirmonitor]{table: "dirmonitors", list: r.q.ListDirMonitors,
		skip: func(m db.Dirmonitor) bool {
			return r.keep["dirmonitors"][m.ID] || (r.f.Systems != nil && m.SystemID.Valid && !r.keep["systems"][m.SystemID.Int64])
		},
		del: func(ctx context.Context, m db.Dirmonitor) error {
			return wrapRemove(r.q.DeleteDirMonitor(ctx, m.ID), "dirmonitor %q", m.Directory)
		}})
}

func (r *restore) pruneDownstreams(ctx context.Context) (int, error) {
	return prune(ctx, pruning[db.Downstream]{table: "downstreams", list: r.q.ListDownstreams,
		skip: func(d db.Downstream) bool { return r.keep["downstreams"][d.ID] },
		del: func(ctx context.Context, d db.Downstream) error {
			return wrapRemove(r.q.DeleteDownstream(ctx, d.ID), "downstream %q", d.Url)
		}})
}

func (r *restore) pruneWebhooks(ctx context.Context) (int, error) {
	return prune(ctx, pruning[db.Webhook]{table: "webhooks", list: r.q.ListWebhooks,
		skip: func(w db.Webhook) bool { return r.keep["webhooks"][w.ID] },
		del: func(ctx context.Context, w db.Webhook) error {
			return wrapRemove(r.q.DeleteWebhook(ctx, w.ID), "webhook %q", w.Url)
		}})
}

// pruneSystems counts what a removed System takes with it (ON DELETE CASCADE), so the result
// matches the review, which lists those under Talkgroups and Units.
func (r *restore) pruneSystems(ctx context.Context) (int, error) {
	cascaded, err := r.cascadeCounts(ctx)
	if err != nil {
		return 0, err
	}
	return prune(ctx, pruning[db.System]{table: "systems", list: r.q.ListSystems,
		skip: func(s db.System) bool { return r.keep["systems"][s.ID] },
		del: func(ctx context.Context, s db.System) error {
			return wrapRemove(r.q.DeleteSystem(ctx, s.ID), "system %q", s.Label)
		},
		weight: func(s db.System) int { return 1 + cascaded[s.ID] }})
}

// cascadeCounts is how many Talkgroups and Units each System has.
func (r *restore) cascadeCounts(ctx context.Context) (map[int64]int, error) {
	tgCounts, err := r.q.CountTalkgroupsPerSystem(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to count talkgroups: %w", err)
	}
	unitCounts, err := r.q.CountUnitsPerSystem(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to count units: %w", err)
	}
	cascaded := map[int64]int{}
	for _, c := range tgCounts {
		cascaded[c.SystemID] += int(c.Talkgroups)
	}
	for _, c := range unitCounts {
		cascaded[c.SystemID] += int(c.Units)
	}
	return cascaded, nil
}

// wrapRemove names the row a failed delete was for: "failed to remove <what>: <err>".
func wrapRemove(err error, what string, args ...any) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("failed to remove %s: %w", fmt.Sprintf(what, args...), err)
}

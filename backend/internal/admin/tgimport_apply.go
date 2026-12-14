package admin

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/revtex/squelch/internal/db"
)

// Talkgroup import modes: what happens to a talkgroup the system already has. A talkgroup
// it doesn't have is always created.
const (
	ImportFill      = "fill"      // set only the fields that are empty today
	ImportOverwrite = "overwrite" // replace every field the file has
	ImportSkip      = "skip"      // leave it as it is
)

// TalkgroupImport is parsed rows to apply to one System.
type TalkgroupImport struct {
	SystemID int64
	Mode     string
	Rows     []ImportRow
}

// TalkgroupImportResult counts what an import did with each talkgroup.
type TalkgroupImportResult struct {
	Created, Updated, Unchanged int
}

// TalkgroupsImport applies rows from the wizard to a system: mode fill (the default) or
// overwrite.
func (o *Operations) TalkgroupsImport(ctx context.Context, params json.RawMessage, callerID int64) (any, error) {
	imp, err := wizardImport(params)
	if err != nil {
		return nil, err
	}
	res, err := o.ImportTalkgroups(ctx, imp, callerID)
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": true, "created": res.Created, "updated": res.Updated, "unchanged": res.Unchanged}, nil
}

func wizardImport(params json.RawMessage) (TalkgroupImport, error) {
	var req struct {
		SystemID int64       `json:"systemId"`
		Mode     string      `json:"mode"`
		Rows     []ImportRow `json:"rows"`
	}
	if err := json.Unmarshal(params, &req); err != nil {
		return TalkgroupImport{}, UserError("invalid request body")
	}
	imp := TalkgroupImport{SystemID: req.SystemID, Mode: req.Mode, Rows: req.Rows}
	switch {
	case imp.SystemID <= 0:
		return imp, UserError("systemId is required")
	case imp.Mode == "":
		imp.Mode = ImportFill
	case imp.Mode != ImportFill && imp.Mode != ImportOverwrite:
		return imp, UserError("mode must be fill or overwrite")
	}
	if len(imp.Rows) == 0 {
		return imp, UserError("there are no rows to import")
	}
	return imp, nil
}

// ImportTalkgroups applies parsed rows to a System, for the wizard and the HTTP import
// alike. Group and tag names are matched without regard to case, and created when the file
// names one that doesn't exist. Of rows for the same talkgroup, the first wins. A finished
// import is audited, and admin pages and listeners are told.
func (o *Operations) ImportTalkgroups(ctx context.Context, imp TalkgroupImport, callerID int64) (TalkgroupImportResult, error) {
	system, err := o.checkTalkgroupImport(ctx, imp)
	if err != nil {
		return TalkgroupImportResult{}, err
	}
	res, err := newTalkgroupImporter(ctx, o.Queries, imp).run()
	if err != nil {
		return res, err
	}
	o.audit(ctx, fmt.Sprintf("admin: talkgroups imported into system %q by %s: %d created, %d updated, %d unchanged (%s)",
		system.Label, o.callerName(ctx, callerID), res.Created, res.Updated, res.Unchanged, imp.Mode))
	for _, topic := range []string{"talkgroups.updated", "groups.updated", "tags.updated"} {
		o.broadcastAdminEvent(topic, nil)
	}
	o.broadcastCFG(ctx)
	return res, nil
}

func (o *Operations) checkTalkgroupImport(ctx context.Context, imp TalkgroupImport) (db.System, error) {
	if imp.Mode != ImportFill && imp.Mode != ImportOverwrite && imp.Mode != ImportSkip {
		return db.System{}, UserError("unknown import mode " + imp.Mode)
	}
	if len(imp.Rows) > MaxImportRows {
		return db.System{}, UserError("too many rows at once")
	}
	system, err := o.Queries.GetSystem(ctx, imp.SystemID)
	if err != nil {
		return system, UserError("system not found")
	}
	for i := range imp.Rows {
		if err := checkLed(imp.Rows[i].Led); err != nil {
			return system, UserError(fmt.Sprintf("row %d: %s", imp.Rows[i].Row, err.Error()))
		}
	}
	return system, nil
}

// talkgroupImporter applies one import's rows.
type talkgroupImporter struct {
	ctx         context.Context
	q           *db.Queries
	imp         TalkgroupImport
	groups, tag labelIndex
	res         TalkgroupImportResult
}

func newTalkgroupImporter(ctx context.Context, q *db.Queries, imp TalkgroupImport) *talkgroupImporter {
	ti := &talkgroupImporter{ctx: ctx, q: q, imp: imp,
		groups: labelIndex{ids: map[string]int64{}, kind: "group", create: q.CreateGroup},
		tag:    labelIndex{ids: map[string]int64{}, kind: "tag", create: q.CreateTag}}
	if gs, err := q.ListGroups(ctx); err == nil {
		for _, g := range gs {
			ti.groups.add(g.Label, g.ID)
		}
	}
	if ts, err := q.ListTags(ctx); err == nil {
		for _, t := range ts {
			ti.tag.add(t.Label, t.ID)
		}
	}
	return ti
}

func (ti *talkgroupImporter) run() (TalkgroupImportResult, error) {
	seen := map[int64]bool{}
	for _, row := range ti.imp.Rows {
		if seen[row.TalkgroupID] {
			continue
		}
		seen[row.TalkgroupID] = true
		if err := ti.apply(row); err != nil {
			return ti.res, err
		}
	}
	return ti.res, nil
}

func (ti *talkgroupImporter) apply(row ImportRow) error {
	tg, err := ti.q.GetTalkgroupBySystemAndTGID(ti.ctx, db.GetTalkgroupBySystemAndTGIDParams{
		SystemID: ti.imp.SystemID, TalkgroupID: row.TalkgroupID})
	if err != nil {
		return ti.create(row)
	}
	if ti.imp.Mode == ImportSkip {
		ti.res.Unchanged++
		return nil
	}
	return ti.update(tg, row)
}

func (ti *talkgroupImporter) create(row ImportRow) error {
	gid, err := ti.groups.id(ti.ctx, row.Group)
	if err != nil {
		return err
	}
	tid, err := ti.tag.id(ti.ctx, row.Tag)
	if err != nil {
		return err
	}
	if _, err := ti.q.CreateTalkgroup(ti.ctx, db.CreateTalkgroupParams{
		SystemID: ti.imp.SystemID, TalkgroupID: row.TalkgroupID,
		Label: ptrToNullStr(trimPtr(row.Label)), Name: ptrToNullStr(trimPtr(row.Name)),
		Frequency: ptrToNullInt(row.Frequency), Led: ptrToNullStr(row.Led),
		GroupID: ptrToNullInt(gid), TagID: ptrToNullInt(tid), Order: valueOr(row.Order, 0),
	}); err != nil {
		return fmt.Errorf("create talkgroup %d: %w", row.TalkgroupID, err)
	}
	ti.res.Created++
	return nil
}

func (ti *talkgroupImporter) update(tg db.Talkgroup, row ImportRow) error {
	next := db.UpdateTalkgroupParams{
		ID: tg.ID, TalkgroupID: tg.TalkgroupID, Label: tg.Label, Name: tg.Name, Frequency: tg.Frequency,
		Led: tg.Led, GroupID: tg.GroupID, TagID: tg.TagID, Order: tg.Order,
	}
	overwrite := ti.imp.Mode == ImportOverwrite
	changed := mergeFields(&next, row, overwrite)
	labelsChanged, err := ti.mergeLabels(&next, row, overwrite)
	if err != nil {
		return err
	}
	if !changed && !labelsChanged {
		ti.res.Unchanged++
		return nil
	}
	if err := ti.q.UpdateTalkgroup(ti.ctx, next); err != nil {
		return fmt.Errorf("update talkgroup %d: %w", row.TalkgroupID, err)
	}
	ti.res.Updated++
	return nil
}

// mergeFields sets the row's label, name, LED, frequency and order on next: in overwrite
// mode every field the row has, otherwise only fields empty today. Order is never empty, so
// only overwrite sets it.
func mergeFields(next *db.UpdateTalkgroupParams, row ImportRow, overwrite bool) bool {
	changed := mergeText(&next.Label, trimPtr(row.Label), overwrite)
	changed = mergeText(&next.Name, trimPtr(row.Name), overwrite) || changed
	changed = mergeText(&next.Led, row.Led, overwrite) || changed
	if row.Frequency != nil && (overwrite || !next.Frequency.Valid) && next.Frequency.Int64 != *row.Frequency {
		next.Frequency, changed = ptrToNullInt(row.Frequency), true
	}
	if row.Order != nil && overwrite && next.Order != *row.Order {
		next.Order, changed = *row.Order, true
	}
	return changed
}

func mergeText(dst *sql.NullString, v *string, overwrite bool) bool {
	if v == nil || (!overwrite && strings.TrimSpace(dst.String) != "") || dst.String == *v {
		return false
	}
	dst.String, dst.Valid = *v, true
	return true
}

// mergeLabels sets the row's group and tag on next, by the same rule as mergeFields.
func (ti *talkgroupImporter) mergeLabels(next *db.UpdateTalkgroupParams, row ImportRow, overwrite bool) (bool, error) {
	groupChanged, err := mergeLabel(ti.ctx, &next.GroupID, row.Group, labelMerge{ti.groups, overwrite})
	if err != nil {
		return false, err
	}
	tagChanged, err := mergeLabel(ti.ctx, &next.TagID, row.Tag, labelMerge{ti.tag, overwrite})
	return groupChanged || tagChanged, err
}

type labelMerge struct {
	index     labelIndex
	overwrite bool
}

func mergeLabel(ctx context.Context, dst *sql.NullInt64, name *string, m labelMerge) (bool, error) {
	if name == nil || (!m.overwrite && dst.Valid) {
		return false, nil
	}
	id, err := m.index.id(ctx, name)
	if err != nil {
		return false, err
	}
	if dst.Valid && dst.Int64 == *id {
		return false, nil
	}
	*dst = ptrToNullInt(id)
	return true, nil
}

// labelIndex finds groups or tags by label, without regard to case, creating any it
// doesn't have.
type labelIndex struct {
	ids    map[string]int64
	kind   string
	create func(ctx context.Context, label string) (int64, error)
}

func (l labelIndex) add(label string, id int64) { l.ids[strings.ToLower(label)] = id }

// id is the row ID for name; nil when name is nil.
func (l labelIndex) id(ctx context.Context, name *string) (*int64, error) {
	if name == nil {
		return nil, nil
	}
	label := strings.TrimSpace(*name)
	if id, ok := l.ids[strings.ToLower(label)]; ok {
		return &id, nil
	}
	id, err := l.create(ctx, label)
	if err != nil {
		return nil, fmt.Errorf("create %s %q: %w", l.kind, *name, err)
	}
	l.add(label, id)
	return &id, nil
}

func valueOr(p *int64, def int64) int64 {
	if p == nil {
		return def
	}
	return *p
}

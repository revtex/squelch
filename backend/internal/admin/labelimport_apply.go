package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// labelImporter creates groups or tags from an import.
type labelImporter struct {
	o        *Operations
	kind     string // "group" or "tag"
	existing func(context.Context) ([]string, error)
	create   func(context.Context, string) error
}

func (o *Operations) groupImporter() labelImporter {
	return labelImporter{o: o, kind: "group",
		existing: func(ctx context.Context) ([]string, error) {
			gs, err := o.Queries.ListGroups(ctx)
			return groupLabels(gs), err
		},
		create: func(ctx context.Context, label string) error { _, err := o.Queries.CreateGroup(ctx, label); return err }}
}

func (o *Operations) tagImporter() labelImporter {
	return labelImporter{o: o, kind: "tag",
		existing: func(ctx context.Context) ([]string, error) {
			ts, err := o.Queries.ListTags(ctx)
			return tagLabels(ts), err
		},
		create: func(ctx context.Context, label string) error { _, err := o.Queries.CreateTag(ctx, label); return err }}
}

// GroupsImport creates the groups from a reviewed CSV that do not exist yet.
func (o *Operations) GroupsImport(ctx context.Context, params json.RawMessage, callerID int64) (any, error) {
	return o.groupImporter().wizard(ctx, params, callerID)
}

// TagsImport creates the tags from a reviewed CSV that do not exist yet.
func (o *Operations) TagsImport(ctx context.Context, params json.RawMessage, callerID int64) (any, error) {
	return o.tagImporter().wizard(ctx, params, callerID)
}

// ImportGroups creates the groups among labels that don't exist yet, matching names without
// regard to case, for the wizard and the HTTP import alike (docs/adr/0020).
func (o *Operations) ImportGroups(ctx context.Context, labels []string, callerID int64) (ImportResult, error) {
	return o.groupImporter().apply(ctx, labels, callerID)
}

// ImportTags creates the tags among labels that don't exist yet, as ImportGroups does.
func (o *Operations) ImportTags(ctx context.Context, labels []string, callerID int64) (ImportResult, error) {
	return o.tagImporter().apply(ctx, labels, callerID)
}

func (li labelImporter) wizard(ctx context.Context, params json.RawMessage, callerID int64) (any, error) {
	var req struct {
		Labels []string `json:"labels"`
	}
	if err := json.Unmarshal(params, &req); err != nil {
		return nil, UserError("invalid request body")
	}
	if len(req.Labels) == 0 {
		return nil, UserError("there are no rows to import")
	}
	res, err := li.apply(ctx, req.Labels, callerID)
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": true, "created": res.Created, "unchanged": res.Unchanged}, nil
}

// apply checks every label, creates the missing ones, then audits the import and tells
// admin pages.
func (li labelImporter) apply(ctx context.Context, labels []string, callerID int64) (ImportResult, error) {
	checked, err := checkLabels(labels)
	if err != nil {
		return ImportResult{}, err
	}
	res, err := li.createMissing(ctx, checked)
	if err != nil {
		return res, err
	}
	li.o.audit(ctx, fmt.Sprintf("admin: %ss imported by %s: %d created, %d already there",
		li.kind, li.o.callerName(ctx, callerID), res.Created, res.Unchanged))
	li.o.broadcastAdminEvent(li.kind+"s.updated", nil)
	return res, nil
}

// checkLabels refuses too many labels or any that checkLabel refuses, before anything is
// written, and returns them trimmed.
func checkLabels(labels []string) ([]string, error) {
	if len(labels) > MaxImportRows {
		return nil, UserError("too many rows at once")
	}
	checked := make([]string, 0, len(labels))
	for _, raw := range labels {
		label, err := checkLabel(raw)
		if err != nil {
			return nil, err
		}
		checked = append(checked, label)
	}
	return checked, nil
}

// createMissing creates each label no existing one matches without regard to case.
func (li labelImporter) createMissing(ctx context.Context, labels []string) (ImportResult, error) {
	have, err := li.existing(ctx)
	if err != nil {
		return ImportResult{}, fmt.Errorf("failed to list %ss: %w", li.kind, err)
	}
	seen := make(map[string]bool, len(have))
	for _, l := range have {
		seen[strings.ToLower(l)] = true
	}
	var res ImportResult
	for _, label := range labels {
		if seen[strings.ToLower(label)] {
			res.Unchanged++
			continue
		}
		if err := li.create(ctx, label); err != nil {
			return res, fmt.Errorf("create %s %q: %w", li.kind, label, err)
		}
		seen[strings.ToLower(label)] = true
		res.Created++
	}
	return res, nil
}

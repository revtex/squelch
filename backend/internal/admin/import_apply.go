package admin

import (
	"context"
	"encoding/json"

	"github.com/revtex/squelch/internal/db"
)

// Import modes: what an import does with a talkgroup or unit the System already has. One
// it doesn't have is always created.
const (
	ImportFill      = "fill"      // set only the fields that are empty today
	ImportOverwrite = "overwrite" // replace every field the file has
	ImportSkip      = "skip"      // leave it as it is
)

// ImportTarget is the System an import writes to and its mode.
type ImportTarget struct {
	SystemID int64
	Mode     string
}

// ImportResult counts what an import did with each talkgroup or unit.
type ImportResult struct {
	Created, Updated, Unchanged int
}

// wizardReply is the import wizard's answer to an applied import.
func (r ImportResult) wizardReply() map[string]any {
	return map[string]any{"ok": true, "created": r.Created, "updated": r.Updated, "unchanged": r.Unchanged}
}

// wizardRequest is what the import wizard sends to apply the rows it reviewed.
type wizardRequest[R any] struct {
	SystemID int64  `json:"systemId"`
	Mode     string `json:"mode"`
	Rows     []R    `json:"rows"`
}

// readWizardRequest reads the wizard's request: a System, mode fill (the default) or
// overwrite, and at least one row.
func readWizardRequest[R any](params json.RawMessage) (ImportTarget, []R, error) {
	var req wizardRequest[R]
	if err := json.Unmarshal(params, &req); err != nil {
		return ImportTarget{}, nil, UserError("invalid request body")
	}
	target := ImportTarget{SystemID: req.SystemID, Mode: req.Mode}
	switch {
	case target.SystemID <= 0:
		return target, nil, UserError("systemId is required")
	case target.Mode == "":
		target.Mode = ImportFill
	case target.Mode != ImportFill && target.Mode != ImportOverwrite:
		return target, nil, UserError("mode must be fill or overwrite")
	}
	if len(req.Rows) == 0 {
		return target, nil, UserError("there are no rows to import")
	}
	return target, req.Rows, nil
}

// checkImportTarget refuses an unknown mode or too many rows, and finds the System.
func (o *Operations) checkImportTarget(ctx context.Context, target ImportTarget, rows int) (db.System, error) {
	if target.Mode != ImportFill && target.Mode != ImportOverwrite && target.Mode != ImportSkip {
		return db.System{}, UserError("unknown import mode " + target.Mode)
	}
	if rows > MaxImportRows {
		return db.System{}, UserError("too many rows at once")
	}
	system, err := o.Queries.GetSystem(ctx, target.SystemID)
	if err != nil {
		return system, UserError("system not found")
	}
	return system, nil
}

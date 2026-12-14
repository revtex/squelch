package admin

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/revtex/squelch/internal/db"
)

// UnitImport is parsed rows to apply to one System.
type UnitImport struct {
	ImportTarget
	Rows []UnitImportRow
}

// UnitsImport applies unit rows from the wizard to a system: mode fill (the default) labels
// only units with no label yet; overwrite replaces labels and order with the file's.
func (o *Operations) UnitsImport(ctx context.Context, params json.RawMessage, callerID int64) (any, error) {
	target, rows, err := readWizardRequest[UnitImportRow](params)
	if err != nil {
		return nil, err
	}
	res, err := o.ImportUnits(ctx, UnitImport{ImportTarget: target, Rows: rows}, callerID)
	if err != nil {
		return nil, err
	}
	return res.wizardReply(), nil
}

// ImportUnits applies parsed rows to a System, for the wizard and the HTTP import alike.
// Of rows for the same unit, the first wins. A finished import is audited and admin pages
// are told.
func (o *Operations) ImportUnits(ctx context.Context, imp UnitImport, callerID int64) (ImportResult, error) {
	system, err := o.checkImportTarget(ctx, imp.ImportTarget, len(imp.Rows))
	if err != nil {
		return ImportResult{}, err
	}
	ui := unitImporter{ctx: ctx, q: o.Queries, imp: imp}
	res, err := ui.run()
	if err != nil {
		return res, err
	}
	o.audit(ctx, fmt.Sprintf("admin: units imported into system %q by %s: %d created, %d updated, %d unchanged (%s)",
		system.Label, o.callerName(ctx, callerID), res.Created, res.Updated, res.Unchanged, imp.Mode))
	o.broadcastAdminEvent("units.updated", nil)
	return res, nil
}

// unitImporter applies one import's rows.
type unitImporter struct {
	ctx context.Context
	q   *db.Queries
	imp UnitImport
	res ImportResult
}

func (ui *unitImporter) run() (ImportResult, error) {
	seen := map[int64]bool{}
	for _, row := range ui.imp.Rows {
		if seen[row.UnitID] {
			continue
		}
		seen[row.UnitID] = true
		if err := ui.apply(row); err != nil {
			return ui.res, err
		}
	}
	return ui.res, nil
}

func (ui *unitImporter) apply(row UnitImportRow) error {
	u, err := ui.q.GetUnitBySystemAndUnitID(ui.ctx, db.GetUnitBySystemAndUnitIDParams{
		SystemID: ui.imp.SystemID, UnitID: row.UnitID})
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return ui.create(row)
	case err != nil:
		return fmt.Errorf("look up unit %d: %w", row.UnitID, err)
	case ui.imp.Mode == ImportSkip:
		ui.res.Unchanged++
		return nil
	}
	return ui.update(u, row)
}

func (ui *unitImporter) create(row UnitImportRow) error {
	if _, err := ui.q.CreateUnit(ui.ctx, db.CreateUnitParams{SystemID: ui.imp.SystemID, UnitID: row.UnitID,
		Label: ptrToNullStr(trimPtr(row.Label)), Order: valueOr(row.Order, 0)}); err != nil {
		return fmt.Errorf("create unit %d: %w", row.UnitID, err)
	}
	ui.res.Created++
	return nil
}

// update sets the row's label (in fill mode only when the unit has none) and, in overwrite
// mode, its order.
func (ui *unitImporter) update(u db.Unit, row UnitImportRow) error {
	overwrite := ui.imp.Mode == ImportOverwrite
	next := db.UpdateUnitParams{ID: u.ID, UnitID: u.UnitID, Label: u.Label, Order: u.Order}
	changed := mergeText(&next.Label, trimPtr(row.Label), overwrite)
	if row.Order != nil && overwrite && next.Order != *row.Order {
		next.Order, changed = *row.Order, true
	}
	if !changed {
		ui.res.Unchanged++
		return nil
	}
	if err := ui.q.UpdateUnit(ui.ctx, next); err != nil {
		return fmt.Errorf("update unit %d: %w", row.UnitID, err)
	}
	ui.res.Updated++
	return nil
}

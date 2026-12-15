package admin

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"

	"github.com/revtex/squelch/internal/db"
)

// UnitImportRow is one unit read from a CSV.
type UnitImportRow struct {
	Row    int     `json:"row"`
	UnitID int64   `json:"unitId"`
	Label  *string `json:"label,omitempty"`
	Order  *int64  `json:"order,omitempty"`
}

// UnitImportPreviewRow is a parsed unit judged against the system.
type UnitImportPreviewRow struct {
	UnitImportRow
	Status  string         `json:"status"`
	Changes []ImportChange `json:"changes"`
}

// UnitImportPreview is what the import wizard's review step shows for units.
type UnitImportPreview struct {
	Rows      []UnitImportPreviewRow `json:"rows"`
	Problems  []ImportProblem        `json:"problems"`
	New       int                    `json:"new"`
	Unchanged int                    `json:"unchanged"`
	Changed   int                    `json:"changed"`
} // @name UnitImportPreview

func readCSV(r io.Reader) ([][]string, error) {
	reader := csv.NewReader(r)
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true
	reader.LazyQuotes = true
	records, err := reader.ReadAll()
	if err != nil {
		return nil, errors.New("the file is not valid CSV")
	}
	if len(records) == 0 {
		return nil, ErrEmptyImport
	}
	return records, nil
}

func csvCell(rec []string, i int) string {
	if i < 0 || i >= len(rec) {
		return ""
	}
	return strings.TrimSpace(rec[i])
}

func blankRecord(rec []string) bool {
	return len(rec) == 0 || (len(rec) == 1 && strings.TrimSpace(rec[0]) == "")
}

// ParseUnitCSV reads a unit CSV: unit_id, label, order, with or without a
// header (radio_id, dec, alpha_tag and priority are taken too). An "all
// systems" export's system column is ignored.
func ParseUnitCSV(r io.Reader) (rows []UnitImportRow, problems []ImportProblem, err error) {
	records, err := readCSV(r)
	if err != nil {
		return nil, nil, err
	}
	idCol, labelCol, orderCol := 0, 1, 2
	start := 0
	first := strings.TrimSpace(records[0][0])
	if first != "" && !unicode.IsDigit(rune(first[0])) {
		idCol, labelCol, orderCol = -1, -1, -1
		start = 1
		for i, raw := range records[0] {
			switch strings.ToLower(strings.TrimSpace(raw)) {
			case "unit_id", "radio_id", "dec", "unit id", "unitid", "id":
				idCol = i
			case "label", "alpha_tag", "alpha tag", "name":
				labelCol = i
			case "order", "priority":
				orderCol = i
			}
		}
		if idCol < 0 {
			return nil, nil, errors.New("no unit id column was found (unit_id, radio_id or dec)")
		}
	}
	for i := start; i < len(records); i++ {
		rec := records[i]
		rowNum := i + 1
		if blankRecord(rec) {
			continue
		}
		if len(rows) >= MaxImportRows {
			problems = append(problems, ImportProblem{Row: rowNum, Reason: "the file has more rows than an import takes"})
			break
		}
		idRaw := csvCell(rec, idCol)
		if idRaw == "" {
			problems = append(problems, ImportProblem{Row: rowNum, Reason: "unit id is missing"})
			continue
		}
		id, perr := strconv.ParseInt(idRaw, 10, 64)
		if perr != nil || id < 0 {
			problems = append(problems, ImportProblem{Row: rowNum, Reason: "unit id is not a number"})
			continue
		}
		row := UnitImportRow{Row: rowNum, UnitID: id}
		if v := csvCell(rec, labelCol); v != "" {
			row.Label = &v
		}
		if v := csvCell(rec, orderCol); v != "" {
			if n, oerr := strconv.ParseInt(v, 10, 64); oerr == nil {
				row.Order = &n
			}
		}
		rows = append(rows, row)
	}
	return rows, problems, nil
}

// PreviewUnitImport judges parsed rows against a system's units.
func PreviewUnitImport(ctx context.Context, q *db.Queries, systemID int64, rows []UnitImportRow, problems []ImportProblem) (UnitImportPreview, error) {
	existing, err := q.ListUnitsBySystem(ctx, systemID)
	if err != nil {
		return UnitImportPreview{}, fmt.Errorf("failed to list units: %w", err)
	}
	byID := make(map[int64]db.Unit, len(existing))
	for _, u := range existing {
		byID[u.UnitID] = u
	}
	out := UnitImportPreview{Rows: []UnitImportPreviewRow{}, Problems: problems}
	if out.Problems == nil {
		out.Problems = []ImportProblem{}
	}
	seen := map[int64]bool{}
	for _, row := range rows {
		if seen[row.UnitID] {
			out.Problems = append(out.Problems, ImportProblem{Row: row.Row, Reason: fmt.Sprintf("unit %d appears more than once; the first row wins", row.UnitID)})
			continue
		}
		seen[row.UnitID] = true
		pr := UnitImportPreviewRow{UnitImportRow: row, Changes: []ImportChange{}}
		u, ok := byID[row.UnitID]
		if !ok {
			pr.Status = "new"
			out.New++
			out.Rows = append(out.Rows, pr)
			continue
		}
		if row.Label != nil && !strings.EqualFold(u.Label.String, *row.Label) {
			pr.Changes = append(pr.Changes, ImportChange{Field: "label", Now: u.Label.String, After: *row.Label})
		}
		// Order is never blank, so only Overwrite takes the file's.
		if row.Order != nil && u.Order != *row.Order {
			pr.Changes = append(pr.Changes, ImportChange{Field: "order", Now: strconv.FormatInt(u.Order, 10), After: strconv.FormatInt(*row.Order, 10)})
		}
		if len(pr.Changes) == 0 {
			pr.Status = "unchanged"
			out.Unchanged++
		} else {
			pr.Status = "changed"
			out.Changed++
		}
		out.Rows = append(out.Rows, pr)
	}
	return out, nil
}

// LabelImportRow is one group or tag label read from a CSV, judged
// against what exists: new or unchanged.
type LabelImportRow struct {
	Row    int    `json:"row"`
	Label  string `json:"label"`
	Status string `json:"status"`
}

// LabelImportPreview is what the import wizard's review step shows for
// groups and tags.
type LabelImportPreview struct {
	Rows      []LabelImportRow `json:"rows"`
	Problems  []ImportProblem  `json:"problems"`
	New       int              `json:"new"`
	Unchanged int              `json:"unchanged"`
} // @name LabelImportPreview

// ParseLabelCSV reads one label per row, from a "label" column when there
// is a header and the first column otherwise.
func ParseLabelCSV(r io.Reader) (labels []LabelImportRow, problems []ImportProblem, err error) {
	records, err := readCSV(r)
	if err != nil {
		return nil, nil, err
	}
	col, start := 0, 0
	for i, raw := range records[0] {
		if h := strings.ToLower(strings.TrimSpace(raw)); h == "label" || h == "name" || h == "group" || h == "tag" {
			col, start = i, 1
			break
		}
	}
	for i := start; i < len(records); i++ {
		rec := records[i]
		rowNum := i + 1
		if blankRecord(rec) {
			continue
		}
		if len(labels) >= MaxImportRows {
			problems = append(problems, ImportProblem{Row: rowNum, Reason: "the file has more rows than an import takes"})
			break
		}
		label := csvCell(rec, col)
		if label == "" {
			problems = append(problems, ImportProblem{Row: rowNum, Reason: "label is missing"})
			continue
		}
		if len(label) > 64 {
			problems = append(problems, ImportProblem{Row: rowNum, Reason: "label must be 64 characters or fewer"})
			continue
		}
		labels = append(labels, LabelImportRow{Row: rowNum, Label: label})
	}
	return labels, problems, nil
}

// PreviewLabelImport marks each parsed label new or unchanged against the
// labels that exist, ignoring case, and flags repeats in the file.
func PreviewLabelImport(existing []string, rows []LabelImportRow, problems []ImportProblem) LabelImportPreview {
	have := make(map[string]bool, len(existing))
	for _, l := range existing {
		have[strings.ToLower(l)] = true
	}
	out := LabelImportPreview{Rows: []LabelImportRow{}, Problems: problems}
	if out.Problems == nil {
		out.Problems = []ImportProblem{}
	}
	seen := map[string]bool{}
	for _, row := range rows {
		key := strings.ToLower(row.Label)
		if seen[key] {
			out.Problems = append(out.Problems, ImportProblem{Row: row.Row, Reason: fmt.Sprintf("%q appears more than once; the first row wins", row.Label)})
			continue
		}
		seen[key] = true
		if have[key] {
			row.Status = "unchanged"
			out.Unchanged++
		} else {
			row.Status = "new"
			out.New++
		}
		out.Rows = append(out.Rows, row)
	}
	return out
}

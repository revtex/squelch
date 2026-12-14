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

// ImportRow is one talkgroup read from a CSV, in the words the file used:
// group and tag are names, resolved (and created) when applied.
type ImportRow struct {
	Row         int     `json:"row"`
	TalkgroupID int64   `json:"talkgroupId"`
	Label       *string `json:"label,omitempty"`
	Name        *string `json:"name,omitempty"`
	Group       *string `json:"group,omitempty"`
	Tag         *string `json:"tag,omitempty"`
	Led         *string `json:"led,omitempty"`
	Frequency   *int64  `json:"frequency,omitempty"`
	Order       *int64  `json:"order,omitempty"`
}

// ImportProblem is a CSV row that could not be read.
type ImportProblem struct {
	Row    int    `json:"row"`
	Reason string `json:"reason"`
}

// Import formats, by the header the file carries.
const (
	FormatSquelch        = "squelch"
	FormatRdioScanner    = "rdio-scanner"
	FormatRadioReference = "radioreference"
)

// ErrEmptyImport is a CSV import file with no rows at all.
var ErrEmptyImport = errors.New("the file is empty")

// MaxImportRows caps a CSV import.
const MaxImportRows = 100_000

type tgColumns struct {
	id, label, name, group, tag, led, frequency, order int
}

// ParseTalkgroupCSV reads a Squelch, rdio-scanner or RadioReference
// talkgroup CSV. A file without a header is read in Squelch column order.
func ParseTalkgroupCSV(r io.Reader) (format string, rows []ImportRow, problems []ImportProblem, err error) {
	reader := csv.NewReader(r)
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true
	reader.LazyQuotes = true
	records, err := reader.ReadAll()
	if err != nil {
		return "", nil, nil, errors.New("the file is not valid CSV")
	}
	if len(records) == 0 {
		return "", nil, nil, ErrEmptyImport
	}

	cols := tgColumns{id: 0, label: 1, name: 2, tag: -1, group: -1, led: 6, frequency: 5, order: 7}
	format = FormatSquelch
	start := 0
	first := strings.TrimSpace(records[0][0])
	if first != "" && !unicode.IsDigit(rune(first[0])) {
		cols = tgColumns{id: -1, label: -1, name: -1, group: -1, tag: -1, led: -1, frequency: -1, order: -1}
		start = 1
		for i, raw := range records[0] {
			switch strings.ToLower(strings.TrimSpace(raw)) {
			case "talkgroup_id", "tgid", "talkgroup id", "talkgroupid":
				cols.id = i
			case "dec", "decimal":
				cols.id = i
				format = FormatRadioReference
			case "alpha_tag":
				cols.label = i
				format = FormatRdioScanner
			case "alpha tag", "alphatag", "label":
				cols.label = i
			case "name", "description":
				cols.name = i
			case "group", "service_type", "service type":
				cols.group = i
			case "category":
				cols.group = i
				format = FormatRadioReference
			case "tag":
				cols.tag = i
			case "led", "led_color", "color", "colour":
				cols.led = i
			case "frequency", "freq":
				cols.frequency = i
			case "order", "priority":
				cols.order = i
			}
		}
		if cols.id < 0 {
			return "", nil, nil, errors.New("no talkgroup id column was found (talkgroup_id, dec or decimal)")
		}
	}

	cell := func(rec []string, i int) string {
		if i < 0 || i >= len(rec) {
			return ""
		}
		return strings.TrimSpace(rec[i])
	}
	str := func(rec []string, i int) *string {
		v := cell(rec, i)
		if v == "" {
			return nil
		}
		return &v
	}
	for i := start; i < len(records); i++ {
		rec := records[i]
		rowNum := i + 1
		if len(rec) == 0 || (len(rec) == 1 && strings.TrimSpace(rec[0]) == "") {
			continue
		}
		if len(rows) >= MaxImportRows {
			problems = append(problems, ImportProblem{Row: rowNum, Reason: "the file has more rows than an import takes"})
			break
		}
		idRaw := cell(rec, cols.id)
		if idRaw == "" {
			problems = append(problems, ImportProblem{Row: rowNum, Reason: "talkgroup id is missing"})
			continue
		}
		id, perr := strconv.ParseInt(idRaw, 10, 64)
		if perr != nil || id < 0 {
			problems = append(problems, ImportProblem{Row: rowNum, Reason: "talkgroup id is not a number"})
			continue
		}
		row := ImportRow{Row: rowNum, TalkgroupID: id, Label: str(rec, cols.label), Name: str(rec, cols.name),
			Group: str(rec, cols.group), Tag: str(rec, cols.tag), Led: str(rec, cols.led)}
		if row.Led != nil {
			l := strings.ToLower(*row.Led)
			if !ledColors[l] {
				problems = append(problems, ImportProblem{Row: rowNum, Reason: fmt.Sprintf("led colour %q is not one the scanner shows", *row.Led)})
				continue
			}
			row.Led = &l
		}
		if v := cell(rec, cols.frequency); v != "" {
			f, ferr := strconv.ParseFloat(v, 64)
			if ferr != nil || f < 0 {
				problems = append(problems, ImportProblem{Row: rowNum, Reason: "frequency is not a number"})
				continue
			}
			if f < 10_000 { // MHz in a RadioReference export
				f *= 1_000_000
			}
			hz := int64(f)
			row.Frequency = &hz
		}
		if v := cell(rec, cols.order); v != "" {
			if n, oerr := strconv.ParseInt(v, 10, 64); oerr == nil {
				row.Order = &n
			}
		}
		rows = append(rows, row)
	}
	return format, rows, problems, nil
}

// ImportChange is one field an import would set: what it is now and what
// the file has. Now is empty for a field with no value yet.
type ImportChange struct {
	Field string `json:"field"`
	Now   string `json:"now"`
	After string `json:"after"`
}

// ImportPreviewRow is a parsed row judged against the system.
type ImportPreviewRow struct {
	ImportRow
	// Status is new, unchanged or changed.
	Status  string         `json:"status"`
	Changes []ImportChange `json:"changes"`
}

// TalkgroupImportPreview is what the import wizard's review step shows.
type TalkgroupImportPreview struct {
	Format    string             `json:"format"`
	Rows      []ImportPreviewRow `json:"rows"`
	Problems  []ImportProblem    `json:"problems"`
	New       int                `json:"new"`
	Unchanged int                `json:"unchanged"`
	Changed   int                `json:"changed"`
}

// PreviewTalkgroupImport judges parsed rows against a system's talkgroups.
// Changes list every field that differs, with the current value, so the
// caller can apply them all or only fill blanks.
func PreviewTalkgroupImport(ctx context.Context, q *db.Queries, systemID int64, format string, rows []ImportRow, problems []ImportProblem) (TalkgroupImportPreview, error) {
	existing, err := q.ListTalkgroupsBySystem(ctx, systemID)
	if err != nil {
		return TalkgroupImportPreview{}, fmt.Errorf("failed to list talkgroups: %w", err)
	}
	byID := map[int64]db.Talkgroup{}
	for _, tg := range existing {
		byID[tg.TalkgroupID] = tg
	}
	groups := map[int64]string{}
	if gs, err := q.ListGroups(ctx); err == nil {
		for _, g := range gs {
			groups[g.ID] = g.Label
		}
	}
	tags := map[int64]string{}
	if ts, err := q.ListTags(ctx); err == nil {
		for _, t := range ts {
			tags[t.ID] = t.Label
		}
	}

	out := TalkgroupImportPreview{Format: format, Rows: []ImportPreviewRow{}, Problems: problems}
	if out.Problems == nil {
		out.Problems = []ImportProblem{}
	}
	seen := map[int64]bool{}
	for _, row := range rows {
		if seen[row.TalkgroupID] {
			out.Problems = append(out.Problems, ImportProblem{Row: row.Row, Reason: fmt.Sprintf("talkgroup %d appears more than once; the first row wins", row.TalkgroupID)})
			continue
		}
		seen[row.TalkgroupID] = true
		pr := ImportPreviewRow{ImportRow: row, Changes: []ImportChange{}}
		tg, ok := byID[row.TalkgroupID]
		if !ok {
			pr.Status = "new"
			out.New++
			out.Rows = append(out.Rows, pr)
			continue
		}
		pr.Changes = importChanges(tg, row, groups, tags)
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

func importChanges(tg db.Talkgroup, row ImportRow, groups, tags map[int64]string) []ImportChange {
	out := []ImportChange{}
	add := func(field, now string, after *string) {
		if after == nil || strings.EqualFold(now, *after) {
			return
		}
		out = append(out, ImportChange{Field: field, Now: now, After: *after})
	}
	add("label", tg.Label.String, row.Label)
	add("name", tg.Name.String, row.Name)
	gNow := ""
	if tg.GroupID.Valid {
		gNow = groups[tg.GroupID.Int64]
	}
	add("group", gNow, row.Group)
	tNow := ""
	if tg.TagID.Valid {
		tNow = tags[tg.TagID.Int64]
	}
	add("tag", tNow, row.Tag)
	add("led", tg.Led.String, row.Led)
	if row.Frequency != nil {
		now := ""
		if tg.Frequency.Valid {
			now = strconv.FormatInt(tg.Frequency.Int64, 10)
		}
		after := strconv.FormatInt(*row.Frequency, 10)
		add("frequency", now, &after)
	}
	// Order is never blank, so Fill leaves it alone and only Overwrite
	// takes the file's.
	if row.Order != nil {
		after := strconv.FormatInt(*row.Order, 10)
		add("order", strconv.FormatInt(tg.Order, 10), &after)
	}
	return out
}

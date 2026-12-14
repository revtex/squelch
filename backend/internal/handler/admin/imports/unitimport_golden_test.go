package imports_test

// The unit import golden test pins what each way of importing units does with the same CSV:
// the HTTP import (POST /api/v1/admin/import/units, modes overwrite and skip) and the import
// wizard (the units.import admin operation, modes fill and overwrite, given the rows the
// wizard's preview reads from the file). It records the reply, the units stored, the audit
// lines and, for the wizard, the events sent. testdata/unitimport_golden.json holds the
// expected snapshot; regenerate it only on purpose:
//
//	go test ./internal/handler/admin/imports/ -run TestUnitImportGolden -update-golden

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/revtex/squelch/internal/admin"
	"github.com/revtex/squelch/internal/db"
)

const unitHeader = "unit_id,label,order\n"

func unitImportScenarios() []tgImportScenario {
	return []tgImportScenario{
		{"new and existing units", unitHeader + "100,New label,5\n200,Two,\n300,Three,1\n400,,\n"},
		{"blank cells", unitHeader + "100,,\n"},
		{"same values as stored", unitHeader + "100,Old,3\n"},
		{"label in other case", unitHeader + "100,old,3\n"},
		{"unit repeated", unitHeader + "300,First,1\n300,Second,2\n"},
		{"bad rows", unitHeader + "abc,Bad id,\n,No id,\n-5,Negative,\n600,Fine,\n700,Bad order,x\n"},
		{"sdrtrunk-style header", "radio_id,alpha_tag,priority\n100,Alias,4\n800,Eight,\n"},
		{"other header names", "id,alpha tag\n100,Other\n"},
		{"all systems export", "system,unit_id,label,order\n11,100,Exported,9\n11,900,Nine,1\n"},
		{"no header", "500,Five,2\n"},
		{"spaces around cells", unitHeader + "  510 ,  Spaced  , 4 \n"},
		{"empty file", ""},
		{"no unit id column", "label,order\nA,1\n"},
		{"unterminated quote", unitHeader + "100,\"open quote,\n"},
	}
}

// seedUnitSystem is System 11 (row 1) with Unit 100 labelled "Old" at order 3 and Unit 200
// with no label.
func seedUnitSystem(t *testing.T, q *db.Queries) {
	t.Helper()
	ctx := context.Background()
	for _, err := range []error{
		second(q.CreateSystem(ctx, db.CreateSystemParams{SystemID: 11, Label: "County"})),
		second(q.CreateUnit(ctx, db.CreateUnitParams{SystemID: 1, UnitID: 100,
			Label: sql.NullString{String: "Old", Valid: true}, Order: 3})),
		second(q.CreateUnit(ctx, db.CreateUnitParams{SystemID: 1, UnitID: 200})),
	} {
		if err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
}

func second[T any](_ T, err error) error { return err }

type unitImportResult struct {
	Status int `json:",omitempty"`
	Reply  any
	Units  []unitImportRow
	Audit  []string
	Events []string `json:",omitempty"`
}

// unitImportRow is a stored unit; a null label is NULL.
type unitImportRow struct {
	Unit  int64
	Label *string
	Order int64
}

func TestUnitImportGolden(t *testing.T) {
	got := map[string]map[string]unitImportResult{}
	for _, sc := range unitImportScenarios() {
		got[sc.name] = map[string]unitImportResult{
			"http overwrite":   runHTTPUnitImport(t, sc.csv, "overwrite"),
			"http skip":        runHTTPUnitImport(t, sc.csv, "skip"),
			"wizard fill":      runWizardUnitImport(t, sc.csv, "fill"),
			"wizard overwrite": runWizardUnitImport(t, sc.csv, "overwrite"),
		}
	}
	raw, err := json.MarshalIndent(got, "", "  ")
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	raw = append(raw, '\n')
	path := filepath.Join("testdata", "unitimport_golden.json")
	if *updateGolden {
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			t.Fatalf("write golden: %v", err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden (run with -update-golden to create it): %v", err)
	}
	if !bytes.Equal(want, raw) {
		t.Errorf("unit import snapshot differs from %s:\n%s", path, firstDiff(string(want), string(raw)))
	}
}

func runHTTPUnitImport(t *testing.T, csvContent, mode string) unitImportResult {
	t.Helper()
	engine, q, tok := importsFixture(t)
	seedUnitSystem(t, q)
	body, ct := multipartCSV(t, map[string]string{"system_id": "1", "mode": mode}, csvContent)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/import/units", body)
	req.Header.Set("Content-Type", ct)
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)
	var reply any
	if err := json.Unmarshal(w.Body.Bytes(), &reply); err != nil {
		t.Fatalf("decode %q: %v", w.Body.String(), err)
	}
	res := readUnitImport(t, q)
	res.Status, res.Reply = w.Code, reply
	return res
}

// runWizardUnitImport sends the rows the wizard's preview reads from the file, as the admin
// page does; a file the preview refuses is recorded as that refusal.
func runWizardUnitImport(t *testing.T, csvContent, mode string) unitImportResult {
	t.Helper()
	_, q, _ := importsFixture(t)
	seedUnitSystem(t, q)
	rows, _, err := admin.ParseUnitCSV(strings.NewReader(csvContent))
	if err != nil {
		res := readUnitImport(t, q)
		res.Reply = "preview refused: " + err.Error()
		return res
	}
	sink := &recordingSink{}
	ops := admin.New(q, admin.Deps{}, sink)
	params, err := json.Marshal(map[string]any{"systemId": 1, "mode": mode, "rows": rows})
	if err != nil {
		t.Fatal(err)
	}
	reply, err := ops.UnitsImport(context.Background(), params, 1)
	if err != nil {
		reply = "error: " + err.Error()
	}
	res := readUnitImport(t, q)
	res.Reply, res.Events = reply, sink.events
	return res
}

func readUnitImport(t *testing.T, q *db.Queries) unitImportResult {
	t.Helper()
	ctx := context.Background()
	var res unitImportResult
	units, err := q.ListUnitsBySystem(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range units {
		res.Units = append(res.Units, unitImportRow{Unit: u.UnitID, Label: nullStr(u.Label), Order: u.Order})
	}
	logs, err := q.ListLogs(ctx, db.ListLogsParams{ToTime: 1 << 40, LevelPattern: "%",
		QueryPattern: "%units imported%", RowLimit: 10})
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range logs {
		res.Audit = append(res.Audit, l.Message)
	}
	return res
}

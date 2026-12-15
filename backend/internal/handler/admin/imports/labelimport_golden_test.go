package imports_test

// The group and tag import golden test pins what each way of importing groups and tags does
// with the same CSV: the HTTP import (POST /api/v1/admin/import/groups and /tags) and the
// import wizard (the groups.import and tags.import admin operations, given every label the
// wizard's preview reads from the file). It records the reply, the labels stored, the audit
// lines and, for the wizard, the events sent. testdata/labelimport_golden.json holds the
// expected snapshot; regenerate it only on purpose:
//
//	go test ./internal/handler/admin/imports/ -run TestLabelImportGolden -update-golden

import (
	"bytes"
	"context"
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

func labelImportScenarios() []tgImportScenario {
	return []tgImportScenario{
		{"new and existing labels", "label\nPolice\nFire\n"},
		{"label in other case", "label\npolice\n"},
		{"label repeated", "label\nFire\nfire\nFire\n"},
		{"no header", "Fire\nEMS\n"},
		{"label in second column", "id,label\n1,Fire\n"},
		{"group and tag headers", "group,tag\nFire,EMS\n"},
		{"blank and long labels", "label\n,x\nOK\n" + strings.Repeat("a", 65) + "\n"},
		{"spaces around labels", "label\n  Spaced  \n"},
		{"header only", "label\n"},
		{"empty file", ""},
		{"unterminated quote", "label\n\"open\n"},
	}
}

// seedLabels is group Police and tag Police.
func seedLabels(t *testing.T, q *db.Queries) {
	t.Helper()
	ctx := context.Background()
	for _, err := range []error{second(q.CreateGroup(ctx, "Police")), second(q.CreateTag(ctx, "Police"))} {
		if err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
}

type labelImportResult struct {
	Status int `json:",omitempty"`
	Reply  any
	Labels []string
	Audit  []string
	Events []string `json:",omitempty"`
}

func TestLabelImportGolden(t *testing.T) {
	got := map[string]map[string]labelImportResult{}
	for _, sc := range labelImportScenarios() {
		got[sc.name] = map[string]labelImportResult{}
		for _, kind := range []string{"groups", "tags"} {
			got[sc.name]["http "+kind] = runHTTPLabelImport(t, sc.csv, kind)
			got[sc.name]["wizard "+kind] = runWizardLabelImport(t, sc.csv, kind)
		}
	}
	raw, err := json.MarshalIndent(got, "", "  ")
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	raw = append(raw, '\n')
	path := filepath.Join("testdata", "labelimport_golden.json")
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
		t.Errorf("label import snapshot differs from %s:\n%s", path, firstDiff(string(want), string(raw)))
	}
}

func runHTTPLabelImport(t *testing.T, csvContent, kind string) labelImportResult {
	t.Helper()
	engine, q, tok := importsFixture(t)
	seedLabels(t, q)
	body, ct := multipartCSV(t, map[string]string{}, csvContent)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/import/"+kind, body)
	req.Header.Set("Content-Type", ct)
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)
	var reply any
	if err := json.Unmarshal(w.Body.Bytes(), &reply); err != nil {
		t.Fatalf("decode %q: %v", w.Body.String(), err)
	}
	res := readLabelImport(t, q, kind)
	res.Status, res.Reply = w.Code, reply
	return res
}

// runWizardLabelImport sends every label the wizard's preview reads from the file; a file
// the preview refuses is recorded as that refusal.
func runWizardLabelImport(t *testing.T, csvContent, kind string) labelImportResult {
	t.Helper()
	_, q, _ := importsFixture(t)
	seedLabels(t, q)
	rows, _, err := admin.ParseLabelCSV(strings.NewReader(csvContent))
	if err != nil {
		res := readLabelImport(t, q, kind)
		res.Reply = "preview refused: " + err.Error()
		return res
	}
	labels := make([]string, 0, len(rows))
	for _, r := range rows {
		labels = append(labels, r.Label)
	}
	sink := &recordingSink{}
	ops := admin.New(q, admin.Deps{}, sink)
	params, err := json.Marshal(map[string]any{"labels": labels})
	if err != nil {
		t.Fatal(err)
	}
	apply := ops.GroupsImport
	if kind == "tags" {
		apply = ops.TagsImport
	}
	reply, err := apply(context.Background(), params, 1)
	if err != nil {
		reply = "error: " + err.Error()
	}
	res := readLabelImport(t, q, kind)
	res.Reply, res.Events = reply, sink.events
	return res
}

func readLabelImport(t *testing.T, q *db.Queries, kind string) labelImportResult {
	t.Helper()
	var res labelImportResult
	groups, tags := labels(t, q)
	stored := groups
	if kind == "tags" {
		stored = tags
	}
	for _, id := range sortedIDs(stored) {
		res.Labels = append(res.Labels, stored[id])
	}
	logs, err := q.ListLogs(context.Background(), db.ListLogsParams{ToTime: 1 << 40, LevelPattern: "%",
		QueryPattern: "%" + kind + " imported%", RowLimit: 10})
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range logs {
		res.Audit = append(res.Audit, l.Message)
	}
	return res
}

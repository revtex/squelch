package imports_test

// The talkgroup import golden test pins what each way of importing talkgroups does with the
// same CSV: the HTTP import (POST /api/v1/admin/import/talkgroups, modes overwrite and skip)
// and the import wizard (the talkgroups.import admin operation, modes fill and overwrite,
// given the rows the wizard's preview reads from the file). It records the reply, the
// talkgroups, groups and tags stored, the audit lines and, for the wizard, the events sent.
// testdata/tgimport_golden.json holds the expected snapshot; regenerate it only on purpose:
//
//	go test ./internal/handler/admin/imports/ -run TestTalkgroupImportGolden -update-golden

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/revtex/squelch/internal/admin"
	"github.com/revtex/squelch/internal/db"
)

var updateGolden = flag.Bool("update-golden", false, "rewrite the import golden files in testdata/")

type tgImportScenario struct {
	name string
	csv  string
}

const tgHeader = "talkgroup_id,label,name,tag,group,frequency,led,order\n"

func tgImportScenarios() []tgImportScenario {
	return []tgImportScenario{
		{"new and existing talkgroups", tgHeader +
			"100,New label,New name,EMS,Fire,852000000,blue,5\n" +
			"200,Two,,,,,,\n" +
			"300,Three,Third,Law,Police,853000000,green,1\n" +
			"400,,,,,,,\n"},
		{"blank cells", tgHeader + "100,,,,,,,\n"},
		{"same values as stored", tgHeader + "100,Old,Old name,Law,Police,851000000,red,3\n"},
		{"talkgroup repeated", tgHeader + "300,First,,,,,,\n300,Second,,,,,,\n"},
		{"bad rows", tgHeader + "abc,Bad id,,,,,,\n,No id,,,,,,\n500,Bad led,,,,,purple,\n600,Fine,,,,,,\n"},
		{"group and tag in other case", tgHeader + "300,Three,,law,police,,,\n"},
		{"rdio-scanner format", "dec,hex,alpha_tag,description,tag,group,priority\n" +
			"100,64,RS label,RS description,Fire Tac,Fire,2\n700,2bc,Seven,,,,\n"},
		{"radioreference format", "Decimal,Hex,Alpha Tag,Description,Mode,Tag,Category\n" +
			"100,64,RR label,RR description,D,Law Dispatch,Sheriff\n"},
		{"no header", "800,Eight,Eighth,1,1,860000000,yellow,2\n"},
		{"frequency in MHz", tgHeader + "900,Nine,,,,851.0125,,\n"},
		{"empty file", ""},
		{"no talkgroup id column", "label,name\nA,B\n"},
		{"unterminated quote", tgHeader + "100,\"open quote,,,,,,\n"},
	}
}

// seedTalkgroupSystem is System 11 (row 1) with Talkgroup 100 fully filled in and 200 blank,
// group Police and tag Law.
func seedTalkgroupSystem(t *testing.T, q *db.Queries) {
	t.Helper()
	ctx := context.Background()
	must := func(_ int64, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	must(q.CreateSystem(ctx, db.CreateSystemParams{SystemID: 11, Label: "County"}))
	must(q.CreateGroup(ctx, "Police"))
	must(q.CreateTag(ctx, "Law"))
	str := func(s string) sql.NullString { return sql.NullString{String: s, Valid: true} }
	num := func(n int64) sql.NullInt64 { return sql.NullInt64{Int64: n, Valid: true} }
	must(q.CreateTalkgroup(ctx, db.CreateTalkgroupParams{SystemID: 1, TalkgroupID: 100, Label: str("Old"),
		Name: str("Old name"), Frequency: num(851000000), Led: str("red"), GroupID: num(1), TagID: num(1), Order: 3}))
	must(q.CreateTalkgroup(ctx, db.CreateTalkgroupParams{SystemID: 1, TalkgroupID: 200}))
}

type tgImportResult struct {
	Status     int `json:",omitempty"`
	Reply      any
	Talkgroups []tgImportRow
	Groups     []string
	Tags       []string
	Audit      []string
	Events     []string `json:",omitempty"`
}

// tgImportRow is a stored talkgroup with its group and tag by label; null is NULL.
type tgImportRow struct {
	TG               int64
	Label, Name, Led *string
	Group, Tag       *string
	Frequency        *int64
	Order            int64
}

func TestTalkgroupImportGolden(t *testing.T) {
	got := map[string]map[string]tgImportResult{}
	for _, sc := range tgImportScenarios() {
		got[sc.name] = map[string]tgImportResult{
			"http overwrite":   runHTTPImport(t, sc.csv, "overwrite"),
			"http skip":        runHTTPImport(t, sc.csv, "skip"),
			"wizard fill":      runWizardImport(t, sc.csv, "fill"),
			"wizard overwrite": runWizardImport(t, sc.csv, "overwrite"),
		}
	}
	raw, err := json.MarshalIndent(got, "", "  ")
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	raw = append(raw, '\n')
	path := filepath.Join("testdata", "tgimport_golden.json")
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
		t.Errorf("talkgroup import snapshot differs from %s:\n%s", path, firstDiff(string(want), string(raw)))
	}
}

func runHTTPImport(t *testing.T, csvContent, mode string) tgImportResult {
	t.Helper()
	engine, q, tok := importsFixture(t)
	seedTalkgroupSystem(t, q)
	body, ct := multipartCSV(t, map[string]string{"system_id": "1", "mode": mode}, csvContent)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/import/talkgroups", body)
	req.Header.Set("Content-Type", ct)
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)
	var reply any
	if err := json.Unmarshal(w.Body.Bytes(), &reply); err != nil {
		t.Fatalf("decode %q: %v", w.Body.String(), err)
	}
	res := readTalkgroupImport(t, q)
	res.Status, res.Reply = w.Code, reply
	return res
}

// runWizardImport sends the rows the wizard's preview reads from the file, as the admin page
// does; a file the preview refuses is recorded as that refusal.
func runWizardImport(t *testing.T, csvContent, mode string) tgImportResult {
	t.Helper()
	_, q, _ := importsFixture(t)
	seedTalkgroupSystem(t, q)
	_, rows, _, err := admin.ParseTalkgroupCSV(strings.NewReader(csvContent))
	if err != nil {
		res := readTalkgroupImport(t, q)
		res.Reply = "preview refused: " + err.Error()
		return res
	}
	sink := &recordingSink{}
	ops := admin.New(q, admin.Deps{}, sink)
	params, err := json.Marshal(map[string]any{"systemId": 1, "mode": mode, "rows": rows})
	if err != nil {
		t.Fatal(err)
	}
	reply, err := ops.TalkgroupsImport(context.Background(), params, 1)
	if err != nil {
		reply = "error: " + err.Error()
	}
	res := readTalkgroupImport(t, q)
	res.Reply, res.Events = reply, sink.events
	return res
}

type recordingSink struct{ events []string }

func (s *recordingSink) BroadcastAdminEvent(topic string, _ any) { s.events = append(s.events, topic) }
func (s *recordingSink) BroadcastCFG(context.Context)            { s.events = append(s.events, "CFG") }
func (s *recordingSink) DisconnectByUser(int64)                  {}
func (s *recordingSink) ClientCount() int                        { return 0 }

func readTalkgroupImport(t *testing.T, q *db.Queries) tgImportResult {
	t.Helper()
	ctx := context.Background()
	var res tgImportResult
	groups, tags := labels(t, q)
	tgs, err := q.ListTalkgroupsBySystem(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, tg := range tgs {
		res.Talkgroups = append(res.Talkgroups, tgImportRow{TG: tg.TalkgroupID, Label: nullStr(tg.Label),
			Name: nullStr(tg.Name), Led: nullStr(tg.Led), Group: labelOf(groups, tg.GroupID),
			Tag: labelOf(tags, tg.TagID), Frequency: nullInt(tg.Frequency), Order: tg.Order})
	}
	for _, id := range sortedIDs(groups) {
		res.Groups = append(res.Groups, groups[id])
	}
	for _, id := range sortedIDs(tags) {
		res.Tags = append(res.Tags, tags[id])
	}
	logs, err := q.ListLogs(ctx, db.ListLogsParams{ToTime: 1 << 40, LevelPattern: "%",
		QueryPattern: "%talkgroups imported%", RowLimit: 10})
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range logs {
		res.Audit = append(res.Audit, l.Message)
	}
	return res
}

func labels(t *testing.T, q *db.Queries) (groups, tags map[int64]string) {
	t.Helper()
	gs, err := q.ListGroups(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ts, err := q.ListTags(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	groups, tags = map[int64]string{}, map[int64]string{}
	for _, g := range gs {
		groups[g.ID] = g.Label
	}
	for _, tg := range ts {
		tags[tg.ID] = tg.Label
	}
	return groups, tags
}

func sortedIDs(m map[int64]string) []int64 {
	ids := make([]int64, 0, len(m))
	for id := int64(1); len(ids) < len(m); id++ {
		if _, ok := m[id]; ok {
			ids = append(ids, id)
		}
	}
	return ids
}

func labelOf(m map[int64]string, id sql.NullInt64) *string {
	if !id.Valid {
		return nil
	}
	l, ok := m[id.Int64]
	if !ok {
		l = fmt.Sprintf("missing #%d", id.Int64)
	}
	return &l
}

func nullStr(s sql.NullString) *string {
	if !s.Valid {
		return nil
	}
	return &s.String
}

func nullInt(n sql.NullInt64) *int64 {
	if !n.Valid {
		return nil
	}
	return &n.Int64
}

func firstDiff(want, got string) string {
	w, g := strings.Split(want, "\n"), strings.Split(got, "\n")
	for i := 0; i < min(len(w), len(g)); i++ {
		if w[i] != g[i] {
			lo := max(i-8, 0)
			return fmt.Sprintf("line %d\nwant:\n%s\ngot:\n%s", i+1,
				strings.Join(w[lo:min(i+4, len(w))], "\n"), strings.Join(g[lo:min(i+4, len(g))], "\n"))
		}
	}
	return fmt.Sprintf("lengths differ: want %d lines, got %d", len(w), len(g))
}

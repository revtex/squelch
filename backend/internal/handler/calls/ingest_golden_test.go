package calls_test

// The ingest golden test pins what both upload endpoints do with a Call, end to end: the
// response, the rows they store (Call, Systems, Talkgroups, Groups, Tags, Units) and the
// event Downstream receives. Each scenario runs against the legacy and the v1 endpoint.
// testdata/ingest_golden.json holds the expected snapshot; regenerate it only on purpose:
//
//	go test ./internal/handler/calls/ -run TestIngestGolden -update-golden

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/revtex/squelch/internal/audio"
	"github.com/revtex/squelch/internal/auth"
	"github.com/revtex/squelch/internal/db"
	"github.com/revtex/squelch/internal/downstream"
	"github.com/revtex/squelch/internal/handler/routes"
)

var updateGolden = flag.Bool("update-golden", false, "rewrite testdata/ingest_golden.json")

const goldenKey = "golden-key"

// goldenTime is every scenario's call time.
var goldenTime = time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)

type recordingNotifier struct {
	mu     sync.Mutex
	events []downstream.CallEvent
}

func (n *recordingNotifier) Notify(e downstream.CallEvent) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.events = append(n.events, e)
}

type ingestScenario struct {
	name        string
	settings    map[string]string                 // on top of goldenSettings
	setup       func(t *testing.T, q *db.Queries) // seed rows before the upload
	fields      map[string]string                 // legacy field names; v1 names are mapped
	contentType string                            // the audio part's Content-Type
	uploads     int                               // 0 means 1
}

// goldenSettings: auto-populate on, no conversion, duplicate detection on.
var goldenSettings = map[string]string{
	"autoPopulateSystems":         "true",
	"audioConversion":             "0",
	"disableDuplicateDetection":   "false",
	"duplicateDetectionTimeFrame": "2000",
}

// v1Names maps the legacy field names that differ on v1.
var v1Names = map[string]string{
	"frequency": "frequencyHz", "duration": "durationMs", "source": "unitId",
}

func ingestScenarios() []ingestScenario {
	base := map[string]string{"systemId": "11", "talkgroupId": "2201"}
	return []ingestScenario{
		{name: "full metadata, everything auto-created", contentType: "audio/wav", fields: merge(base, map[string]string{
			"systemLabel": "County P25", "talkgroupLabel": "PD Main", "talkgroupName": "Police Dispatch",
			"talkgroupTag": "Law Dispatch", "talkgroupGroup": "Police", "frequency": "851012500",
			"duration": "4200", "site": "North", "channel": "7", "decoder": "P25 Phase 1",
			"patches":     `[2202,2203]`,
			"sources":     `[{"pos":0,"src":4001,"tag":"Unit 4001"},{"pos":1.5,"src":4002,"tag":""}]`,
			"frequencies": `[{"freq":851012500,"error_count":2,"spike_count":1},{"errorCount":1,"spikeCount":3}]`,
		})},
		{name: "explicit source, alias and counts win", contentType: "audio/mpeg", fields: merge(base, map[string]string{
			"source": "5001", "talkerAlias": "CAR 12", "errorCount": "9", "spikeCount": "8",
			"sources":     `[{"pos":0,"src":4001,"tag":"Unit 4001"}]`,
			"frequencies": `[{"error_count":2,"spike_count":1}]`,
		})},
		{name: "unknown content type stored as octet-stream", contentType: "text/html", fields: base},
		{name: "unknown system with auto-populate off", contentType: "audio/wav", fields: base,
			settings: map[string]string{"autoPopulateSystems": "false"}},
		{name: "unknown talkgroup on a system that does not auto-populate", contentType: "audio/wav",
			fields: base, setup: seedSystem(0, sql.NullString{})},
		{name: "blacklisted talkgroup", contentType: "audio/wav", fields: base,
			setup: seedSystem(1, sql.NullString{String: "[2200, 2201]", Valid: true})},
		{name: "duplicate within the window", contentType: "audio/wav", fields: base, uploads: 2},
		{name: "existing talkgroup backfilled", contentType: "audio/wav", setup: seedEmptyTalkgroup,
			fields: merge(base, map[string]string{"talkgroupLabel": "PD Main", "talkgroupName": "Police Dispatch",
				"talkgroupTag": "Law Dispatch", "talkgroupGroup": "Police"})},
		{name: "existing talkgroup labels kept", contentType: "audio/wav", setup: seedLabelledTalkgroup,
			fields: merge(base, map[string]string{"talkgroupLabel": "Other", "talkgroupName": "Other name"})},
	}
}

func seedSystem(autoTalkgroups int64, blacklist sql.NullString) func(*testing.T, *db.Queries) {
	return func(t *testing.T, q *db.Queries) {
		t.Helper()
		if _, err := q.CreateSystem(context.Background(), db.CreateSystemParams{
			SystemID: 11, Label: "Seeded", AutoPopulateTalkgroups: autoTalkgroups, BlacklistsJson: blacklist,
		}); err != nil {
			t.Fatalf("CreateSystem: %v", err)
		}
	}
}

func seedEmptyTalkgroup(t *testing.T, q *db.Queries) {
	t.Helper()
	seedTalkgroup(t, q, db.CreateTalkgroupParams{TalkgroupID: 2201})
}

func seedLabelledTalkgroup(t *testing.T, q *db.Queries) {
	t.Helper()
	seedTalkgroup(t, q, db.CreateTalkgroupParams{TalkgroupID: 2201,
		Label: sql.NullString{String: "Kept", Valid: true}, Name: sql.NullString{String: "Kept name", Valid: true}})
}

func seedTalkgroup(t *testing.T, q *db.Queries, p db.CreateTalkgroupParams) {
	t.Helper()
	seedSystem(1, sql.NullString{})(t, q)
	sys, err := q.GetSystemBySystemID(context.Background(), 11)
	if err != nil {
		t.Fatalf("GetSystemBySystemID: %v", err)
	}
	p.SystemID = sys.ID
	if _, err := q.CreateTalkgroup(context.Background(), p); err != nil {
		t.Fatalf("CreateTalkgroup: %v", err)
	}
}

func merge(a, b map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		out[k] = v
	}
	return out
}

// goldenEngine is a full engine with a recording Downstream notifier.
func goldenEngine(t *testing.T, sc ingestScenario) (*gin.Engine, *db.Queries, *recordingNotifier) {
	t.Helper()
	sqlDB, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	q := db.New(sqlDB)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	for k, v := range merge(goldenSettings, sc.settings) {
		if err := q.UpsertSetting(ctx, db.UpsertSettingParams{Key: k, Value: v}); err != nil {
			t.Fatalf("UpsertSetting: %v", err)
		}
	}
	if _, err := q.CreateAPIKey(ctx, db.CreateAPIKeyParams{Key: auth.HashAPIKey(goldenKey)}); err != nil {
		t.Fatalf("CreateAPIKey: %v", err)
	}
	if sc.setup != nil {
		sc.setup(t, q)
	}
	notifier := &recordingNotifier{}
	r := gin.New()
	routes.RegisterRoutes(r, routes.Deps{
		Queries: q, RateLimiter: auth.NewRateLimiter(ctx), Version: "test",
		Processor:          audio.NewProcessor(t.TempDir(), audio.NewWorkerPool(ctx)),
		DownstreamNotifier: notifier,
	})
	return r, q, notifier
}

// goldenBody is the multipart body for one endpoint.
func goldenBody(t *testing.T, sc ingestScenario, v1 bool) (*bytes.Buffer, string) {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fields := merge(sc.fields, map[string]string{"dateTime": fmt.Sprint(goldenTime.Unix())})
	for k, v := range fields {
		name := k
		if v1 {
			name, v = v1Field(k, v)
		}
		if err := w.WriteField(name, v); err != nil {
			t.Fatalf("WriteField: %v", err)
		}
	}
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="audio"; filename="call.wav"`)
	h.Set("Content-Type", sc.contentType)
	part, err := w.CreatePart(h)
	if err != nil {
		t.Fatalf("CreatePart: %v", err)
	}
	_, _ = part.Write([]byte("RIFF\x24\x00\x00\x00WAVEfmt "))
	_ = w.Close()
	return &buf, w.FormDataContentType()
}

func v1Field(name, value string) (string, string) {
	if name == "dateTime" {
		return "startedAt", goldenTime.Format(time.RFC3339)
	}
	if n, ok := v1Names[name]; ok {
		return n, value
	}
	return name, value
}

type goldenResult struct {
	Responses  []any
	Calls      []db.GetCallRow
	Systems    []db.System
	Talkgroups []db.Talkgroup
	Groups     []db.Group
	Tags       []db.Tag
	Units      []db.Unit
	Downstream []downstream.CallEvent
}

func runGolden(t *testing.T, sc ingestScenario, v1 bool) goldenResult {
	t.Helper()
	r, q, notifier := goldenEngine(t, sc)
	var res goldenResult
	for range max(sc.uploads, 1) {
		res.Responses = append(res.Responses, uploadOnce(t, r, sc, v1))
	}
	res.collect(t, q)
	res.Downstream = notifier.events
	return res
}

func uploadOnce(t *testing.T, r *gin.Engine, sc ingestScenario, v1 bool) any {
	t.Helper()
	body, ct := goldenBody(t, sc, v1)
	path := "/api/call-upload"
	if v1 {
		path = "/api/v1/calls"
	}
	req := httptest.NewRequest(http.MethodPost, path, body)
	req.Header.Set("Content-Type", ct)
	if v1 {
		req.Header.Set("Authorization", "Bearer "+goldenKey)
	} else {
		req.Header.Set("X-API-Key", goldenKey)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	var parsed any
	if err := json.Unmarshal(w.Body.Bytes(), &parsed); err != nil {
		parsed = w.Body.String()
	}
	return map[string]any{"status": w.Code, "body": parsed}
}

func (res *goldenResult) collect(t *testing.T, q *db.Queries) {
	t.Helper()
	ctx := context.Background()
	var err error
	must := func(e error) {
		if e != nil {
			t.Fatalf("read back: %v", e)
		}
	}
	res.Systems, err = q.ListSystems(ctx)
	must(err)
	res.Talkgroups, err = q.ListAllTalkgroups(ctx)
	must(err)
	res.Groups, err = q.ListGroups(ctx)
	must(err)
	res.Tags, err = q.ListTags(ctx)
	must(err)
	for _, s := range res.Systems {
		units, uerr := q.ListUnitsBySystem(ctx, s.ID)
		must(uerr)
		res.Units = append(res.Units, units...)
	}
	for id := int64(1); ; id++ {
		row, gerr := q.GetCall(ctx, id)
		if gerr != nil {
			break
		}
		res.Calls = append(res.Calls, row)
	}
}

// datedPath is the day folder the processor stores audio under.
var datedPath = regexp.MustCompile(`\d{4}/\d{2}/\d{2}/`)

func TestIngestGolden(t *testing.T) {
	got := map[string]goldenResult{}
	for _, sc := range ingestScenarios() {
		for _, v1 := range []bool{false, true} {
			api := "legacy"
			if v1 {
				api = "v1"
			}
			got[api+": "+sc.name] = runGolden(t, sc, v1)
		}
	}
	raw, err := json.MarshalIndent(got, "", "  ")
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	raw = append(datedPath.ReplaceAll(raw, []byte("YYYY/MM/DD/")), '\n')
	path := filepath.Join("testdata", "ingest_golden.json")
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
		t.Errorf("ingest snapshot differs from %s:\n%s", path, firstDiff(string(want), string(raw)))
	}
}

// firstDiff shows the lines around the first difference.
func firstDiff(want, got string) string {
	w, g := strings.Split(want, "\n"), strings.Split(got, "\n")
	for i := 0; i < min(len(w), len(g)); i++ {
		if w[i] != g[i] {
			lo := max(i-6, 0)
			return fmt.Sprintf("line %d\nwant:\n%s\ngot:\n%s", i+1,
				strings.Join(w[lo:min(i+4, len(w))], "\n"), strings.Join(g[lo:min(i+4, len(g))], "\n"))
		}
	}
	return fmt.Sprintf("lengths differ: want %d lines, got %d", len(w), len(g))
}

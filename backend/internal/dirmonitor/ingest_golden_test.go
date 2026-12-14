package dirmonitor

// The folder ingest golden test pins what a Trunk Recorder or SDRTrunk recording becomes: the
// monitor's result line, the rows stored (Call, Systems, Talkgroups, Groups, Tags, Units), the
// event Downstream receives and the files left in the folder.
// testdata/ingest_golden.json holds the expected snapshot; regenerate it only on purpose:
//
//	go test ./internal/dirmonitor/ -run TestFolderIngestGolden -update-golden

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/revtex/squelch/internal/db"
	"github.com/revtex/squelch/internal/ingest"
)

var updateGolden = flag.Bool("update-golden", false, "rewrite testdata/ingest_golden.json")

type recordingNotifier struct {
	mu     sync.Mutex
	events []ingest.CallEvent
}

func (n *recordingNotifier) Notify(e ingest.CallEvent) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.events = append(n.events, e)
}

type folderScenario struct {
	name     string
	settings map[string]string
	setup    func(t *testing.T, q *db.Queries)
	monitor  db.Dirmonitor
	files    []folderFile // written in order; the last of each call triggers handleFile
}

type folderFile struct {
	name    string
	content []byte
	trigger bool
	// mtime, when set, is the file's modification time: the date of a recording whose
	// Recorder writes no metadata.
	mtime int64
}

// trSidecar is a Trunk Recorder sidecar with every field Squelch reads. sysNum 0 leaves
// sys_num out, so the System is found by its short_name.
func trSidecar(start, sourceNum, sysNum int64) []byte {
	fields := map[string]any{
		"start_time": start, "stop_time": start + 4, "call_length": 4.2, "freq": 851012500,
		"talkgroup": 2201, "short_name": "county", "talkgroup_tag": "Law Dispatch",
		"talkgroup_alpha_tag": "PD Main", "talkgroup_description": "Police Dispatch",
		"talkgroup_group": "Police", "source_num": sourceNum,
		"srcList":            json.RawMessage(`[{"pos":0,"src":4001,"tag":"Unit 4001"},{"pos":1.5,"src":4002,"tag":""}]`),
		"freqList":           json.RawMessage(`[{"freq":851012500,"error_count":2,"spike_count":1},{"freq":851012500,"error_count":1,"spike_count":3}]`),
		"patched_talkgroups": json.RawMessage(`[2202]`),
	}
	if sysNum != 0 {
		fields["sys_num"] = sysNum
	}
	data, _ := json.Marshal(fields)
	return data
}

// trCall is one Trunk Recorder call on system 11: the audio, then the sidecar that triggers it.
func trCall(stem string, start, sourceNum int64) []folderFile {
	return trCallOn(stem, start, sourceNum, 11)
}

func trCallOn(stem string, start, sourceNum, sysNum int64) []folderFile {
	return []folderFile{
		{name: stem + ".mp3", content: fakeAudioData()},
		{name: stem + ".json", content: trSidecar(start, sourceNum, sysNum), trigger: true},
	}
}

// seedDestinations is two Systems whose row IDs differ from their radio numbers: row 1 is
// System 11 with Talkgroups 2201 (row 1) and 2202 (row 2), and row 2 is System 1.
func seedDestinations(t *testing.T, q *db.Queries) {
	t.Helper()
	ctx := context.Background()
	for _, s := range []db.CreateSystemParams{{SystemID: 11, Label: "County"}, {SystemID: 1, Label: "Other", AutoPopulateTalkgroups: 1}} {
		if _, err := q.CreateSystem(ctx, s); err != nil {
			t.Fatal(err)
		}
	}
	for _, tg := range []int64{2201, 2202} {
		if err := q.UpsertTalkgroup(ctx, db.UpsertTalkgroupParams{SystemID: 1, TalkgroupID: tg}); err != nil {
			t.Fatal(err)
		}
	}
}

// proScanCall is one ProScan recording: audio only, dated by its modification time.
func proScanCall(name string) []folderFile {
	return []folderFile{{name: name, content: fakeAudioData(), trigger: true, mtime: 1700000000}}
}

func folderScenarios() []folderScenario {
	tr := db.Dirmonitor{ID: 1, Type: "trunk-recorder"}
	trDelete := tr
	trDelete.DeleteAfter = 1
	return []folderScenario{
		{name: "trunk recorder, everything auto-created, files deleted", monitor: trDelete,
			files: trCall("call_1", 1700000000, 4001)},
		{name: "trunk recorder without source_num", monitor: tr, files: trCall("call_1", 1700000000, 0)},
		{name: "unknown system with auto-populate off", monitor: tr, files: trCall("call_1", 1700000000, 4001),
			settings: map[string]string{"autoPopulateSystems": "false"}},
		{name: "blacklisted talkgroup", monitor: tr, files: trCall("call_1", 1700000000, 4001),
			setup: func(t *testing.T, q *db.Queries) {
				t.Helper()
				if _, err := q.CreateSystem(context.Background(), db.CreateSystemParams{SystemID: 11, Label: "Seeded",
					AutoPopulateTalkgroups: 1, BlacklistsJson: sql.NullString{String: "[2201]", Valid: true}}); err != nil {
					t.Fatalf("CreateSystem: %v", err)
				}
			}},
		{name: "duplicate within the window", monitor: tr,
			files: append(trCall("call_1", 1700000000, 4001), trCall("call_2", 1700000001, 4001)...)},
		{name: "trunk recorder system found by short_name", monitor: tr, files: trCallOn("call_1", 1700000000, 4001, 0)},
		{name: "fixed system and talkgroup", setup: seedDestinations, files: proScanCall("rec_1.mp3"),
			monitor: db.Dirmonitor{ID: 1, Type: "proscan", SystemID: sql.NullInt64{Int64: 1, Valid: true},
				TalkgroupID: sql.NullInt64{Int64: 2, Valid: true}}},
		{name: "fixed system, talkgroup from the file name", setup: seedDestinations, files: proScanCall("2201.mp3"),
			monitor: db.Dirmonitor{ID: 1, Type: "proscan", SystemID: sql.NullInt64{Int64: 1, Valid: true},
				Mask: sql.NullString{String: "#TG", Valid: true}}},
		{name: "trunk recorder ignores a fixed system", setup: seedDestinations, files: trCall("call_1", 1700000000, 4001),
			monitor: db.Dirmonitor{ID: 1, Type: "trunk-recorder", SystemID: sql.NullInt64{Int64: 2, Valid: true}}},
		{name: "unknown talkgroup on a system that does not auto-populate", monitor: tr,
			files: trCall("call_1", 1700000000, 4001), setup: func(t *testing.T, q *db.Queries) {
				t.Helper()
				if _, err := q.CreateSystem(context.Background(), db.CreateSystemParams{SystemID: 11, Label: "Seeded"}); err != nil {
					t.Fatalf("CreateSystem: %v", err)
				}
			}},
	}
}

type folderResult struct {
	Results    []string
	Calls      []db.GetCallRow
	Systems    []db.System
	Talkgroups []db.Talkgroup
	Groups     []db.Group
	Tags       []db.Tag
	Units      []db.Unit
	Downstream []ingest.CallEvent
	FilesLeft  []string
}

func runFolderScenario(t *testing.T, sc folderScenario) folderResult {
	t.Helper()
	ctx := context.Background()
	_, q := newWatcherTestDB(t)
	settings := map[string]string{"autoPopulateSystems": "true", "audioConversion": "0",
		"disableDuplicateDetection": "false", "duplicateDetectionTimeFrame": "2000"}
	for k, v := range sc.settings {
		settings[k] = v
	}
	for k, v := range settings {
		if err := q.UpsertSetting(ctx, db.UpsertSettingParams{Key: k, Value: v}); err != nil {
			t.Fatalf("UpsertSetting: %v", err)
		}
	}
	if sc.setup != nil {
		sc.setup(t, q)
	}
	processor, _ := newWatcherProcessor(t)
	notifier := &recordingNotifier{}
	svc := NewService(Deps{Queries: q, Processor: processor, Notifier: notifier})
	dir := t.TempDir()
	sc.monitor.Directory = dir
	var res folderResult
	for _, f := range sc.files {
		path := filepath.Join(dir, f.name)
		if err := os.WriteFile(path, f.content, 0o600); err != nil {
			t.Fatalf("write %s: %v", f.name, err)
		}
		if f.mtime != 0 {
			if err := os.Chtimes(path, time.Unix(f.mtime, 0), time.Unix(f.mtime, 0)); err != nil {
				t.Fatal(err)
			}
		}
		if f.trigger {
			svc.handleFile(ctx, sc.monitor, path)
			snap, _ := svc.Status(sc.monitor.ID)
			res.Results = append(res.Results, strings.ReplaceAll(snap.LastResult, dir, "DIR"))
		}
	}
	res.collect(t, q, dir)
	res.Downstream = notifier.events
	return res
}

func (res *folderResult) collect(t *testing.T, q *db.Queries, dir string) {
	t.Helper()
	ctx := context.Background()
	must := func(err error) {
		if err != nil {
			t.Fatalf("read back: %v", err)
		}
	}
	var err error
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
	entries, err := os.ReadDir(dir)
	must(err)
	for _, e := range entries {
		res.FilesLeft = append(res.FilesLeft, e.Name())
	}
	sort.Strings(res.FilesLeft)
}

var datedPath = regexp.MustCompile(`\d{4}/\d{2}/\d{2}/`)

func TestFolderIngestGolden(t *testing.T) {
	got := map[string]folderResult{}
	for _, sc := range folderScenarios() {
		got[sc.name] = runFolderScenario(t, sc)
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
		t.Errorf("folder ingest snapshot differs from %s:\n%s", path, firstDiff(string(want), string(raw)))
	}
}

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

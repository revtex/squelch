package admin

import (
	"context"
	"database/sql"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/revtex/squelch/internal/db"
)

var updateGolden = flag.Bool("update-golden", false, "rewrite testdata/restore_golden.json from the current code")

// restoreScenario is one restore against the same live database.
type restoreScenario struct {
	name   string
	mode   string
	caller int64
	// drop names the file's tables left out, so Replace must leave those alone.
	drop []string
	// oldMonitor adds a live folder monitor linked to the System the file lacks.
	oldMonitor bool
}

// restoreRun is what one restore did: its result, every table afterwards, and what it told
// the rest of the server.
type restoreRun struct {
	Result         any                         `json:"result"`
	Error          string                      `json:"error,omitempty"`
	Tables         map[string][]map[string]any `json:"tables"`
	Events         []string                    `json:"events"`
	Reloads        map[string]int              `json:"reloads"`
	Transcriber    [][]any                     `json:"transcriber"`
	Whisper        bool                        `json:"whisperAvailable"`
	BrokersUpdated []int64                     `json:"brokersUpdated"`
	BrokersRemoved []int64                     `json:"brokersRemoved"`
	Audit          []string                    `json:"audit"`
}

type recordingTranscriber struct {
	*fakeTranscriber
	calls [][]any
}

func (r *recordingTranscriber) Reload(enabled bool, url, model, lang string, diarize bool) bool {
	r.calls = append(r.calls, []any{enabled, url, model, lang, diarize})
	return true
}

func TestRestoreGolden(t *testing.T) {
	scenarios := []restoreScenario{
		{name: "merge every table", mode: "merge", caller: 1},
		{name: "replace every table, caller is not the primary admin", mode: "replace", caller: 2},
		{name: "replace with a monitor on a removed system", mode: "replace", caller: 1, oldMonitor: true},
		{name: "replace without systems", mode: "replace", caller: 1, drop: []string{"systems", "units", "dirmonitors"}},
		{name: "replace only settings and brokers", mode: "replace", caller: 1, drop: []string{
			"users", "groups", "tags", "systems", "talkgroups", "units", "apiKeys", "dirmonitors", "downstreams", "webhooks"}},
		{name: "unknown mode", mode: "overwrite", caller: 1},
	}
	got := map[string]restoreRun{}
	for _, s := range scenarios {
		got[s.name] = runRestoreScenario(t, s)
	}
	compareGolden(t, got)
}

func runRestoreScenario(t *testing.T, s restoreScenario) restoreRun {
	t.Helper()
	ops, q := newTestOperations(t, "")
	sink := &recordingSink{}
	dirs, downs := &countingReloader{}, &countingReloader{}
	tr := &recordingTranscriber{fakeTranscriber: &fakeTranscriber{}}
	brokers := &fakeTRSync{}
	ops.Events = sink
	ops.Deps.DirMonitorReload, ops.Deps.DownstreamReload = dirs, downs
	ops.Deps.TranscriberReload, ops.Deps.TRInstances = tr, brokers
	seedRestoreLive(t, q, s.oldMonitor)

	file := restoreFile(s.mode)
	for _, table := range s.drop {
		delete(file, table)
	}
	run := restoreRun{Reloads: map[string]int{}}
	res, err := ops.ImportConfig(context.Background(), params(t, file), s.caller)
	run.Result = res
	if err != nil {
		run.Error = err.Error()
	}
	run.Tables = dumpTables(t, q)
	run.Events = sink.topics
	run.Reloads["dirmonitors"], run.Reloads["downstreams"] = dirs.n, downs.n
	run.Transcriber, run.Whisper = tr.calls, ops.Deps.WhisperAvailable
	run.BrokersUpdated, run.BrokersRemoved = brokers.updated, brokers.removed
	run.Audit = auditLines(t, q)
	return run
}

func compareGolden(t *testing.T, got map[string]restoreRun) {
	t.Helper()
	data, err := json.MarshalIndent(got, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join("testdata", "restore_golden.json")
	if *updateGolden {
		if err := os.MkdirAll("testdata", 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, append(data, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden (run with -update-golden to create it): %v", err)
	}
	if string(want) != string(append(data, '\n')) {
		t.Errorf("restore snapshot differs from %s; diff it against a run with -update-golden", path)
	}
}

func ns(s string) sql.NullString { return sql.NullString{String: s, Valid: true} }
func ni(n int64) sql.NullInt64   { return sql.NullInt64{Int64: n, Valid: true} }

// seedRestoreLive fills every table a restore touches. IDs come out in order: users 1-4,
// groups and tags 1-2, systems 1-3, talkgroups 1-3, units 1-3.
func seedRestoreLive(t *testing.T, q *db.Queries, oldMonitor bool) {
	t.Helper()
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, u := range [][2]string{{"admin", "admin"}, {"bob", "admin"}, {"alice", "listener"}, {"carol", "listener"}} {
		createRawUser(t, q, u[0], u[1])
	}
	for _, s := range [][2]string{{"publicAccess", "true"}, {"transcriptionEnabled", "false"}, {"transcriptionModel", "ggml-base"}} {
		must(q.UpsertSetting(ctx, db.UpsertSettingParams{Key: s[0], Value: s[1]}))
	}
	for _, l := range []string{"Fire", "Police"} {
		_, err := q.CreateGroup(ctx, l)
		must(err)
	}
	for _, l := range []string{"Dispatch", "Tac"} {
		_, err := q.CreateTag(ctx, l)
		must(err)
	}
	for i, l := range []string{"MARCS", "County", "Old"} {
		_, err := q.CreateSystem(ctx, db.CreateSystemParams{SystemID: int64(i + 1), Label: l, AutoPopulateTalkgroups: 1})
		must(err)
	}
	seedRestoreRadio(t, q, oldMonitor)
	seedRestoreTargets(t, q)
}

func seedRestoreRadio(t *testing.T, q *db.Queries, oldMonitor bool) {
	t.Helper()
	ctx := context.Background()
	for _, tg := range []db.UpsertTalkgroupParams{
		{SystemID: 1, TalkgroupID: 41011, Label: ns("LC FD"), GroupID: ni(1), TagID: ni(1)},
		{SystemID: 1, TalkgroupID: 41021, Label: ns("LCSO"), GroupID: ni(2), TagID: ni(2)},
		{SystemID: 3, TalkgroupID: 900, Label: ns("Old TG")},
	} {
		if err := q.UpsertTalkgroup(ctx, tg); err != nil {
			t.Fatal(err)
		}
	}
	for _, u := range []db.CreateUnitParams{{SystemID: 1, UnitID: 7001}, {SystemID: 1, UnitID: 7002}, {SystemID: 3, UnitID: 9001}} {
		if _, err := q.CreateUnit(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	monitors := []db.CreateDirMonitorParams{
		{Directory: "/rec/a", Type: "trunk-recorder", SystemID: ni(1), TalkgroupID: ni(1)},
		{Directory: "/rec/b", Type: "sdrtrunk"},
	}
	if oldMonitor {
		monitors = append(monitors, db.CreateDirMonitorParams{Directory: "/rec/old", Type: "trunk-recorder", SystemID: ni(3)})
	}
	for _, d := range monitors {
		if _, err := q.CreateDirMonitor(ctx, d); err != nil {
			t.Fatal(err)
		}
	}
}

func seedRestoreTargets(t *testing.T, q *db.Queries) {
	t.Helper()
	ctx := context.Background()
	for _, k := range []db.CreateAPIKeyParams{{Key: "key-a", SystemsJson: ns("[1]"), CreatedAt: 1}, {Key: "key-b", CreatedAt: 1}} {
		if _, err := q.CreateAPIKey(ctx, k); err != nil {
			t.Fatal(err)
		}
	}
	for _, u := range []string{"https://a.example/", "https://b.example/"} {
		if _, err := q.CreateDownstream(ctx, db.CreateDownstreamParams{Url: u, ApiKey: "k", Label: u}); err != nil {
			t.Fatal(err)
		}
	}
	for _, w := range [][2]string{{"generic", "https://hook.example/x"}, {"discord", "https://discord.example/y"}} {
		if _, err := q.CreateWebhook(ctx, db.CreateWebhookParams{Type: w[0], Url: w[1], Label: w[1]}); err != nil {
			t.Fatal(err)
		}
	}
	createBroker(t, q, "north", "", 1)
	createBroker(t, q, "south", "", 1)
}

// restoreFile is a backup from another server: its IDs mean nothing here.
func restoreFile(mode string) map[string]any {
	null := map[string]any{"Valid": false}
	str := func(s string) map[string]any { return map[string]any{"String": s, "Valid": true} }
	num := func(n int64) map[string]any { return map[string]any{"Int64": n, "Valid": true} }
	return map[string]any{
		"mode": mode,
		"settings": []map[string]any{{"key": "publicAccess", "value": "false"}, {"key": "transcriptionEnabled", "value": "true"},
			{"key": "noSuchSetting", "value": "1"}, {"key": "jwtSecret", "value": "stolen"}},
		"groups": []map[string]any{{"id": 50, "label": "Fire"}, {"id": 51, "label": "EMS"}},
		"tags":   []map[string]any{{"id": 60, "label": "Dispatch"}, {"id": 61, "label": "Ops"}},
		"systems": []map[string]any{{"id": 90, "system_id": 1, "label": "MARCS Lake", "auto_populate_talkgroups": 0, "order": 2},
			{"id": 91, "system_id": 2, "label": "County"}, {"id": 92, "system_id": 4, "label": "New", "led": str("red")}},
		"talkgroups": []map[string]any{
			{"id": 70, "system_id": 90, "talkgroup_id": 41011, "label": str("LC FD Disp"), "group_id": num(50), "tag_id": num(61)},
			{"id": 71, "system_id": 90, "talkgroup_id": 41031, "label": str("LC EMS"), "group_id": num(51), "tag_id": num(99)},
			{"id": 72, "system_id": 92, "talkgroup_id": 5, "name": str("New five"), "group_id": null},
			{"id": 73, "system_id": 88, "talkgroup_id": 777},
		},
		"units": []map[string]any{{"id": 1, "system_id": 90, "unit_id": 7001, "label": str("Engine 1")},
			{"id": 2, "system_id": 92, "unit_id": 7100}, {"id": 3, "system_id": 88, "unit_id": 1}},
		"users": []map[string]any{{"username": "admin", "role": "listener", "disabled": 1}, {"username": "bob", "role": "listener"},
			{"username": "alice", "role": "admin", "disabled": 1}, {"username": "dave", "role": "listener"}, {"username": "  "}},
		"apiKeys": []map[string]any{{"id": 5, "key": "key-a", "ident": "uploader", "systems_json": "[90,92]"},
			{"id": 6, "key": "key-c", "systems_json": "[88]", "call_rate_limit": 30}},
		"dirmonitors": []map[string]any{{"id": 1, "directory": "/rec/a", "type": "sdrtrunk", "system_id": num(90), "talkgroup_id": num(70)},
			{"id": 2, "directory": "/rec/c", "type": "trunk-recorder", "system_id": num(88), "talkgroup_id": num(999)}},
		"downstreams": []map[string]any{{"url": "https://a.example/", "api_key": "new", "label": "A", "systems_json": "[91]"},
			{"url": "ftp://bad.example/", "api_key": "x"}, {"url": "https://c.example/", "api_key": "c", "label": "C"}},
		"webhooks": []map[string]any{{"type": "generic", "url": "https://hook.example/x", "label": "hook", "secret": "s"},
			{"type": "generic", "url": "https://discord.example/y", "label": "generic twin"}, {"type": "generic", "url": "notaurl"}},
		"trInstances": []map[string]any{
			{"label": "north", "instance_id": "tr-north", "broker_url": "tcp://192.0.2.10:1883", "base_topic": "tr", "enabled": 0},
			{"label": "east", "instance_id": "tr-east", "broker_url": "tcp://192.0.2.11:1883", "base_topic": "tr", "enabled": 1, "qos": 1},
			{"label": "", "broker_url": "tcp://192.0.2.12:1883"}},
	}
}

// dumpTables reads every table a restore touches, without the values that change from run
// to run (timestamps, password hashes).
func dumpTables(t *testing.T, q *db.Queries) map[string][]map[string]any {
	t.Helper()
	ctx := context.Background()
	out := map[string][]map[string]any{}
	add := func(name string, rows any, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("list %s: %v", name, err)
		}
		out[name] = stableRows(t, rows)
	}
	settings, err := q.ListSettings(ctx)
	add("settings", settings, err)
	users, err := q.ListUsers(ctx)
	add("users", users, err)
	addUserPasswords(ctx, q, out["users"])
	groups, err := q.ListGroups(ctx)
	add("groups", groups, err)
	tags, err := q.ListTags(ctx)
	add("tags", tags, err)
	systems, err := q.ListSystems(ctx)
	add("systems", systems, err)
	tgs, err := q.ListAllTalkgroups(ctx)
	add("talkgroups", tgs, err)
	units, err := q.ListAllUnits(ctx)
	add("units", units, err)
	keys, err := q.ListAPIKeys(ctx)
	add("apiKeys", keys, err)
	mons, err := q.ListDirMonitors(ctx)
	add("dirmonitors", mons, err)
	downs, err := q.ListDownstreams(ctx)
	add("downstreams", downs, err)
	hooks, err := q.ListWebhooks(ctx)
	add("webhooks", hooks, err)
	brokers, err := q.ListTRInstances(ctx)
	add("trInstances", brokers, err)
	return out
}

func stableRows(t *testing.T, rows any) []map[string]any {
	t.Helper()
	data, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	var out []map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	for _, row := range out {
		for _, k := range []string{"created_at", "updated_at", "last_seen_at", "last_used_at"} {
			delete(row, k)
		}
	}
	return out
}

// addUserPasswords notes whether each user still has the seeded password, since a restored
// user gets a random one.
func addUserPasswords(ctx context.Context, q *db.Queries, users []map[string]any) {
	for _, u := range users {
		name, _ := u["username"].(string)
		row, err := q.GetUserByUsername(ctx, name)
		u["seededPassword"] = err == nil && row.PasswordHash == "x"
	}
}

func auditLines(t *testing.T, q *db.Queries) []string {
	t.Helper()
	logs, err := q.ListLogs(context.Background(), db.ListLogsParams{ToTime: 1 << 62, LevelPattern: "%", QueryPattern: "%", RowLimit: 100})
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(logs))
	for _, l := range logs {
		out = append(out, l.Message)
	}
	return out
}

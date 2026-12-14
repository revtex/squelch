package calls_test

// The search golden test pins what GET /calls returns for each filter, sort, page and
// caller, errors included, on both the v1 and the legacy path. testdata/search_golden.json
// holds the expected snapshot; regenerate it only on purpose:
//
//	go test ./internal/handler/calls/ -run TestSearchGolden -update-golden

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/revtex/squelch/internal/auth"
	"github.com/revtex/squelch/internal/db"
)

type searchScenario struct {
	name    string
	who     string // "" anonymous, else a key of searchSeed.tokens
	private bool   // publicAccess off
	path    string
}

type searchSeed struct {
	tokens map[string]string
}

// searchTime is the first call's time; call n is n minutes later.
const searchTime = 1700000000

func searchScenarios() []searchScenario {
	return []searchScenario{
		{name: "anonymous, no filter", path: "/api/v1/calls"},
		{name: "anonymous with public access off", private: true, path: "/api/v1/calls"},
		{name: "legacy path", path: "/api/calls?limit=2"},
		{name: "legacy path, bad page", path: "/api/calls?page=x"},
		{name: "one system", path: "/api/v1/calls?system_ids=1"},
		{name: "systems repeated", path: "/api/v1/calls?system_ids=2,1,2"},
		{name: "legacy single system", path: "/api/v1/calls?system_id=2"},
		{name: "systems list wins over single", path: "/api/v1/calls?system_ids=1&system_id=2"},
		{name: "systems list of blanks", path: "/api/v1/calls?system_ids=,%20,"},
		{name: "bad system id", path: "/api/v1/calls?system_ids=1,x"},
		{name: "talkgroups", path: "/api/v1/calls?talkgroup_ids=1,3"},
		{name: "legacy single talkgroup", path: "/api/v1/calls?talkgroup_id=2"},
		{name: "bad talkgroup id", path: "/api/v1/calls?talkgroup_ids=abc"},
		{name: "group", path: "/api/v1/calls?groups=Police"},
		{name: "groups, one unknown", path: "/api/v1/calls?groups=Police,Nope"},
		{name: "unknown group", path: "/api/v1/calls?groups=Nope"},
		{name: "unknown group before a bad date", path: "/api/v1/calls?groups=Nope&date_from=abc"},
		{name: "legacy single group", path: "/api/v1/calls?group=Fire"},
		{name: "tag", path: "/api/v1/calls?tags=EMS"},
		{name: "unknown tag", path: "/api/v1/calls?tag=Nope"},
		{name: "group and tag", path: "/api/v1/calls?groups=Police,Fire&tags=Law"},
		{name: "date range", path: "/api/v1/calls?date_from=1700000120&date_to=1700000300"},
		{name: "bad date_from", path: "/api/v1/calls?date_from=abc"},
		{name: "bad date_to", path: "/api/v1/calls?date_to=1.5"},
		{name: "transcript", path: "/api/v1/calls?transcript=fire"},
		{name: "sort ascending", path: "/api/v1/calls?sort=asc&limit=3"},
		{name: "sort in capitals", path: "/api/v1/calls?sort=DESC&limit=3"},
		{name: "bad sort", path: "/api/v1/calls?sort=up"},
		{name: "second page", path: "/api/v1/calls?page=2&limit=3"},
		{name: "page past the end", path: "/api/v1/calls?page=9&limit=3"},
		{name: "page zero", path: "/api/v1/calls?page=0"},
		{name: "limit zero", path: "/api/v1/calls?limit=0"},
		{name: "bad limit", path: "/api/v1/calls?limit=abc"},
		{name: "limit over 100", path: "/api/v1/calls?limit=500"},
		{name: "anonymous bookmarked only", path: "/api/v1/calls?bookmarked_only=true"},
		{name: "admin", who: "admin", path: "/api/v1/calls"},
		{name: "admin with public access off", who: "admin", private: true, path: "/api/v1/calls?limit=2"},
		{name: "admin bookmarked only", who: "admin", path: "/api/v1/calls?bookmarked_only=true"},
		{name: "listener with one talkgroup", who: "listener", path: "/api/v1/calls"},
		{name: "listener with one talkgroup, short page", who: "listener", path: "/api/v1/calls?limit=2"},
		{name: "listener with one talkgroup, second page", who: "listener", path: "/api/v1/calls?page=2&limit=4"},
		{name: "listener bookmarked only", who: "listener", path: "/api/v1/calls?bookmarked_only=true"},
		{name: "listener with one system", who: "listener2", path: "/api/v1/calls"},
		{name: "listener filtering outside their grant", who: "listener2", path: "/api/v1/calls?system_ids=1"},
		{name: "listener whose grants can't be read", who: "listener3", path: "/api/v1/calls"},
		{name: "listener with one talkgroup on a system with a talkgroup-less call", who: "listener4",
			path: "/api/v1/calls"},
	}
}

// seedSearch fills the database the scenarios search. Systems: row 1 is System 11
// "County", row 2 is System 22 "City". Talkgroups: row 1 is 2201 (Police, Law), row 2 is
// 2202 (Fire, EMS), both on row 1; row 3 is 3301 on row 2, with no label, group or tag.
func seedSearch(t *testing.T, q *db.Queries) searchSeed {
	t.Helper()
	ctx := context.Background()
	must := func(_ int64, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	must(q.CreateGroup(ctx, "Police"))
	must(q.CreateGroup(ctx, "Fire"))
	must(q.CreateTag(ctx, "Law"))
	must(q.CreateTag(ctx, "EMS"))
	must(q.CreateSystem(ctx, db.CreateSystemParams{SystemID: 11, Label: "County"}))
	must(q.CreateSystem(ctx, db.CreateSystemParams{SystemID: 22, Label: "City"}))
	str := func(s string) sql.NullString { return sql.NullString{String: s, Valid: true} }
	num := func(n int64) sql.NullInt64 { return sql.NullInt64{Int64: n, Valid: true} }
	must(q.CreateTalkgroup(ctx, db.CreateTalkgroupParams{SystemID: 1, TalkgroupID: 2201, Label: str("PD Disp"),
		Name: str("Police Dispatch"), Led: str("blue"), GroupID: num(1), TagID: num(1)}))
	must(q.CreateTalkgroup(ctx, db.CreateTalkgroupParams{SystemID: 1, TalkgroupID: 2202, Label: str("FD"),
		GroupID: num(2), TagID: num(2)}))
	must(q.CreateTalkgroup(ctx, db.CreateTalkgroupParams{SystemID: 2, TalkgroupID: 3301}))
	seedSearchCalls(t, q, must)
	return searchSeed{tokens: map[string]string{
		"admin":     searchUser(t, q, "admin", auth.RoleAdmin, sql.NullString{}, []int64{2}),
		"listener":  searchUser(t, q, "listener", auth.RoleListener, str(`[{"id":1,"talkgroups":[1]}]`), []int64{1, 3, 4}),
		"listener2": searchUser(t, q, "listener2", auth.RoleListener, str(`[2]`), nil),
		"listener3": searchUser(t, q, "listener3", auth.RoleListener, str(`not json`), nil),
		"listener4": searchUser(t, q, "listener4", auth.RoleListener, str(`[{"id":2,"talkgroups":[3]}]`), nil),
	}}
}

// seedSearchCalls adds nine calls, one a minute: talkgroups 1, 2, 3, 1, 2, 3, 1, none, 1
// (call 8 is on System row 2 with no talkgroup). Call 1 carries every optional field;
// calls 2 and 5 have transcripts.
func seedSearchCalls(t *testing.T, q *db.Queries, must func(int64, error)) {
	t.Helper()
	ctx := context.Background()
	talkgroups := []int64{1, 2, 3, 1, 2, 3, 1, 0, 1}
	for i, tg := range talkgroups {
		p := db.CreateCallParams{AudioPath: "a/call.wav", AudioName: "call.wav", AudioType: "audio/wav",
			DateTime: searchTime + int64(i)*60, SystemID: 1}
		if tg == 3 || tg == 0 {
			p.SystemID = 2
		}
		if tg != 0 {
			p.TalkgroupID = sql.NullInt64{Int64: tg, Valid: true}
		}
		if i == 0 {
			fullCall(&p)
		}
		must(q.CreateCall(ctx, p))
	}
	for call, text := range map[int64]string{2: "engine fire on main", 5: "traffic stop"} {
		must(q.CreateTranscription(ctx, db.CreateTranscriptionParams{CallID: call, Text: text, CreatedAt: searchTime}))
	}
}

func fullCall(p *db.CreateCallParams) {
	num := func(n int64) sql.NullInt64 { return sql.NullInt64{Int64: n, Valid: true} }
	str := func(s string) sql.NullString { return sql.NullString{String: s, Valid: true} }
	p.Frequency, p.Duration, p.Source = num(851012500), num(4200), num(7001)
	p.ErrorCount, p.SpikeCount = num(2), num(1)
	p.Site, p.Channel, p.Decoder, p.TalkerAlias = str("Site 3"), str("ch 5"), str("P25"), str("Engine 4")
}

// searchUser creates a user with the given grants and bookmarks and signs them in.
func searchUser(t *testing.T, q *db.Queries, name, role string, grants sql.NullString, bookmarks []int64) string {
	t.Helper()
	ctx := context.Background()
	uid, err := q.CreateUser(ctx, db.CreateUserParams{Username: name, PasswordHash: "x", Role: role,
		SystemsJson: grants, CreatedAt: searchTime, UpdatedAt: searchTime})
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	for _, call := range bookmarks {
		if _, err := q.CreateBookmark(ctx, db.CreateBookmarkParams{CallID: call,
			UserID: sql.NullInt64{Int64: uid, Valid: true}, CreatedAt: searchTime}); err != nil {
			t.Fatalf("CreateBookmark: %v", err)
		}
	}
	tok, _, err := auth.GenerateToken(uid, name, role, time.Now().Add(time.Hour).Unix())
	if err != nil {
		t.Fatalf("GenerateToken: %v", err)
	}
	return tok
}

type searchResult struct {
	Status int
	Body   any
}

func TestSearchGolden(t *testing.T) {
	engine, q, _ := engineWithCalls(t)
	seed := seedSearch(t, q)
	got := map[string]searchResult{}
	for _, sc := range searchScenarios() {
		got[sc.name] = runSearch(t, engine, q, seed, sc)
	}
	raw, err := json.MarshalIndent(got, "", "  ")
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	raw = append(raw, '\n')
	path := filepath.Join("testdata", "search_golden.json")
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
		t.Errorf("search snapshot differs from %s:\n%s", path, firstDiff(string(want), string(raw)))
	}
}

func runSearch(t *testing.T, engine http.Handler, q *db.Queries, seed searchSeed, sc searchScenario) searchResult {
	t.Helper()
	public := "true"
	if sc.private {
		public = "false"
	}
	if err := q.UpsertSetting(context.Background(), db.UpsertSettingParams{Key: "publicAccess", Value: public}); err != nil {
		t.Fatalf("UpsertSetting: %v", err)
	}
	req := httptest.NewRequest(http.MethodGet, sc.path, nil)
	if sc.who != "" {
		req.Header.Set("Authorization", "Bearer "+seed.tokens[sc.who])
	}
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)
	var body any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("%s: decode %q: %v", sc.name, w.Body.String(), err)
	}
	return searchResult{Status: w.Code, Body: body}
}

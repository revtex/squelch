package ws

import (
	"context"
	"database/sql"
	"encoding/json"
	"testing"

	"github.com/revtex/squelch/internal/db"
)

// The config's JSON is a wire contract with the scanner: a talkgroup's
// group and tag are labels, unset fields are left out, systems and
// talkgroups are never null, and only the display settings that are set
// appear.
func TestBuildCFGPayload_Shape(t *testing.T) {
	ctx := context.Background()
	q := newWSTestDB(t)
	seedCFG(ctx, t, q)
	for k, v := range map[string]string{"time12hFormat": "true", "keypadBeeps": "uniden", "shareableLinks": "false"} {
		if err := q.UpsertSetting(ctx, db.UpsertSettingParams{Key: k, Value: v}); err != nil {
			t.Fatal(err)
		}
	}
	payload, err := buildCFGPayload(ctx, q, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(payload)
	want := `{"keypadBeeps":"uniden","shareableLinks":false,"systems":[` +
		`{"id":1,"systemId":11,"label":"North","ledColor":"red","talkgroups":[` +
		`{"id":1,"talkgroupId":101,"label":"N PD","name":"North Police","group":"Police","tag":"Law Dispatch","ledColor":"blue","frequency":851012500},` +
		`{"id":2,"talkgroupId":102}]},` +
		`{"id":2,"systemId":22,"label":"Empty","talkgroups":[]}],"time12hFormat":true}`
	if string(got) != want {
		t.Errorf("payload\n got %s\nwant %s", got, want)
	}
}

func TestBuildCFGPayload_NoSystems(t *testing.T) {
	payload, err := buildCFGPayload(context.Background(), newWSTestDB(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := json.Marshal(payload); string(got) != `{"systems":[]}` {
		t.Errorf("payload = %s, want {\"systems\":[]}", got)
	}
}

func seedCFG(ctx context.Context, t *testing.T, q *db.Queries) {
	t.Helper()
	str := func(s string) sql.NullString { return sql.NullString{String: s, Valid: true} }
	num := func(n int64) sql.NullInt64 { return sql.NullInt64{Int64: n, Valid: true} }
	must := func(_ int64, err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	group, err := q.CreateGroup(ctx, "Police")
	must(group, err)
	tag, err := q.CreateTag(ctx, "Law Dispatch")
	must(tag, err)
	north, err := q.CreateSystem(ctx, db.CreateSystemParams{SystemID: 11, Label: "North", Led: str("red"), Order: 1})
	must(north, err)
	must(q.CreateSystem(ctx, db.CreateSystemParams{SystemID: 22, Label: "Empty", Order: 2}))
	must(q.CreateTalkgroup(ctx, db.CreateTalkgroupParams{SystemID: north, TalkgroupID: 101,
		Label: str("N PD"), Name: str("North Police"), Frequency: num(851012500), Led: str("blue"),
		GroupID: num(group), TagID: num(tag), Order: 1}))
	must(q.CreateTalkgroup(ctx, db.CreateTalkgroupParams{SystemID: north, TalkgroupID: 102, Order: 2}))
}

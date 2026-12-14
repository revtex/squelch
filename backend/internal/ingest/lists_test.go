package ingest

import (
	"database/sql"
	"testing"
	"time"

	"github.com/revtex/squelch/internal/db"
)

func TestFillFromLists(t *testing.T) {
	sources := sql.NullString{String: `[{"pos":0,"src":4001},{"pos":1,"src":4002,"tag":"CAR 12"}]`, Valid: true}
	freqs := sql.NullString{String: `[{"error_count":2,"spike_count":1},{"errorCount":1,"spikeCount":3}]`, Valid: true}
	c := &Call{Sources: sources, Frequencies: freqs}
	c.fillFromLists()
	if c.Source.Int64 != 4001 || !c.Source.Valid {
		t.Errorf("Source = %+v, want 4001 (the first entry)", c.Source)
	}
	if c.TalkerAlias.String != "CAR 12" {
		t.Errorf("TalkerAlias = %+v, want the first non-empty tag", c.TalkerAlias)
	}
	if c.ErrorCount.Int64 != 3 || c.SpikeCount.Int64 != 4 || !c.ErrorCount.Valid || !c.SpikeCount.Valid {
		t.Errorf("counts = %+v %+v, want 3 and 4", c.ErrorCount, c.SpikeCount)
	}
}

func TestFillFromListsKeepsSentValues(t *testing.T) {
	c := &Call{
		Source: sql.NullInt64{Int64: 9, Valid: true}, TalkerAlias: sql.NullString{String: "sent", Valid: true},
		SpikeCount:  sql.NullInt64{Int64: 0, Valid: true},
		Sources:     sql.NullString{String: `[{"src":4001,"tag":"list"}]`, Valid: true},
		Frequencies: sql.NullString{String: `[{"error_count":2}]`, Valid: true},
	}
	c.fillFromLists()
	if c.Source.Int64 != 9 || c.TalkerAlias.String != "sent" {
		t.Errorf("sent values replaced: %+v %+v", c.Source, c.TalkerAlias)
	}
	if c.ErrorCount.Valid {
		t.Errorf("ErrorCount = %+v; a sent spike count leaves both counts as sent", c.ErrorCount)
	}
}

func TestListsIgnoreBadEntries(t *testing.T) {
	for _, raw := range []string{"", "not json", "[]", `[{"src":0}]`, `[{"src":"4001"}]`, `[{"tag":"x"}]`} {
		if got := primarySource(raw); got.Valid {
			t.Errorf("primarySource(%q) = %+v, want NULL", raw, got)
		}
	}
	for _, raw := range []string{"", "not json", "[]", `[{"freq":1}]`, `[{"error_count":"2"}]`} {
		if e, s := errorSpikeCounts(raw); e.Valid || s.Valid {
			t.Errorf("errorSpikeCounts(%q) = %+v %+v, want NULL", raw, e, s)
		}
	}
	if got := firstSourceTag(`[{"tag":""},{"tag":5}]`); got.Valid {
		t.Errorf("firstSourceTag = %+v, want NULL", got)
	}
}

func TestIsBlacklisted(t *testing.T) {
	list := func(s string) sql.NullString { return sql.NullString{String: s, Valid: true} }
	cases := []struct {
		list sql.NullString
		want bool
	}{
		{sql.NullString{}, false}, {list(" "), false}, {list("not json"), false},
		{list("[1, 2201]"), true}, {list("[2200]"), false},
	}
	for _, c := range cases {
		if got := isBlacklisted(c.list, 2201); got != c.want {
			t.Errorf("isBlacklisted(%+v) = %v, want %v", c.list, got, c.want)
		}
	}
}

func TestNeedsBackfill(t *testing.T) {
	empty := db.Talkgroup{}
	full := db.Talkgroup{Label: nullString("a"), Name: nullString("b"),
		GroupID: sql.NullInt64{Int64: 1, Valid: true}, TagID: sql.NullInt64{Int64: 1, Valid: true}}
	if needsBackfill(empty, TalkgroupInfo{}) {
		t.Error("nothing to fill from, yet backfill")
	}
	for _, info := range []TalkgroupInfo{{Label: "x"}, {Name: "x"}, {Tag: "x"}, {Group: "x"}} {
		if !needsBackfill(empty, info) {
			t.Errorf("empty talkgroup and %+v: no backfill", info)
		}
		if needsBackfill(full, info) {
			t.Errorf("full talkgroup and %+v: backfill would replace a value", info)
		}
	}
}

func TestCalPayloadOnlySetFields(t *testing.T) {
	r := &run{call: &Call{Time: time.Unix(1700000000, 0), Site: nullString("North"),
		ErrorCount: sql.NullInt64{Int64: 0, Valid: true}}, callID: 7, relPath: "2026/01/02/a.wav", audioType: "audio/wav",
		system: db.System{ID: 2, SystemID: 11}, talkgroup: db.Talkgroup{ID: 3, TalkgroupID: 2201}}
	p := r.calPayload()
	want := map[string]any{"id": int64(7), "audioName": "a.wav", "audioType": "audio/wav", "dateTime": int64(1700000000),
		"systemId": int64(11), "system": int64(2), "talkgroupId": int64(2201), "talkgroup": int64(3),
		"site": "North", "errorCount": int64(0)}
	if len(p) != len(want) {
		t.Fatalf("payload = %v, want %v", p, want)
	}
	for k, v := range want {
		if p[k] != v {
			t.Errorf("payload[%q] = %v (%T), want %v (%T)", k, p[k], p[k], v, v)
		}
	}
}

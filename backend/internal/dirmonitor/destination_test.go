package dirmonitor

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"github.com/revtex/squelch/internal/db"
)

func TestDestination(t *testing.T) {
	link := func(n int64) sql.NullInt64 { return sql.NullInt64{Int64: n, Valid: true} }
	cases := []struct {
		name      string
		monitor   db.Dirmonitor
		sys, tg   int64
		wantLabel string
	}{
		{"system and talkgroup links", db.Dirmonitor{Type: "proscan", SystemID: link(1), TalkgroupID: link(2)}, 11, 2202, ""},
		{"system link keeps the file's talkgroup", db.Dirmonitor{Type: "dsdplus", SystemID: link(1)}, 11, 77, ""},
		{"talkgroup link names its system", db.Dirmonitor{Type: "generic", TalkgroupID: link(2)}, 11, 2202, ""},
		{"no links keep the file", db.Dirmonitor{Type: "sdrtrunk"}, 5, 77, "From file"},
		{"trunk recorder ignores links", db.Dirmonitor{Type: "Trunk-Recorder", SystemID: link(2)}, 5, 77, "From file"},
	}
	_, q := newWatcherTestDB(t)
	seedDestinations(t, q)
	svc := NewService(Deps{Queries: q})
	for _, c := range cases {
		parsed := &ParsedCall{SystemID: 5, SystemLabel: "From file", TalkgroupID: 77}
		dest, err := svc.destination(context.Background(), c.monitor)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		dest.apply(parsed)
		if parsed.SystemID != c.sys || parsed.TalkgroupID != c.tg || parsed.SystemLabel != c.wantLabel {
			t.Errorf("%s: got system %d %q, talkgroup %d; want %d %q, %d", c.name,
				parsed.SystemID, parsed.SystemLabel, parsed.TalkgroupID, c.sys, c.wantLabel, c.tg)
		}
	}
}

func TestDestinationRefusesAMissingRow(t *testing.T) {
	_, q := newWatcherTestDB(t)
	svc := NewService(Deps{Queries: q})
	_, err := svc.destination(context.Background(), db.Dirmonitor{Type: "proscan", SystemID: sql.NullInt64{Int64: 42, Valid: true}})
	if err == nil || !strings.Contains(err.Error(), "the monitor's system (row 42)") {
		t.Errorf("err = %v, want the missing system named", err)
	}
}

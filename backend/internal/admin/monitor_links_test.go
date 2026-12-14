package admin

import (
	"context"
	"database/sql"
	"testing"

	"github.com/revtex/squelch/internal/db"
)

// linkedFixture is a System with two Talkgroups, a folder monitor sending to the first, and
// an unlinked monitor.
func linkedFixture(t *testing.T) (ops *Operations, q *db.Queries, sys, tgLinked, tgFree int64, reload *countingReloader, sink *recordingSink) {
	t.Helper()
	ops, q = newTestOperations(t, "")
	reload, sink = &countingReloader{}, &recordingSink{}
	ops.Deps.DirMonitorReload, ops.Events = reload, sink
	sys = createSystem(t, ops, 11, "County")
	tgLinked = createTalkgroup(t, ops, sys, 2201, "PD Main")
	tgFree = createTalkgroup(t, ops, sys, 2202, "PD Tac")
	for _, m := range []db.CreateDirMonitorParams{
		{Directory: "/rec/linked", Type: "trunk-recorder", SystemID: sql.NullInt64{Int64: sys, Valid: true},
			TalkgroupID: sql.NullInt64{Int64: tgLinked, Valid: true}},
		{Directory: "/rec/free", Type: "sdrtrunk"},
	} {
		if _, err := q.CreateDirMonitor(context.Background(), m); err != nil {
			t.Fatal(err)
		}
	}
	return ops, q, sys, tgLinked, tgFree, reload, sink
}

func monitorByDir(t *testing.T, q *db.Queries, dir string) db.Dirmonitor {
	t.Helper()
	mons, err := q.ListDirMonitors(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range mons {
		if m.Directory == dir {
			return m
		}
	}
	t.Fatalf("monitor %s is gone", dir)
	return db.Dirmonitor{}
}

func TestSystemsDelete_UnlinksItsMonitorsAndReloadsThem(t *testing.T) {
	ops, q, sys, _, _, reload, sink := linkedFixture(t)
	if _, err := ops.SystemsDelete(context.Background(), params(t, map[string]any{"id": sys}), 1); err != nil {
		t.Fatalf("SystemsDelete: %v", err)
	}
	m := monitorByDir(t, q, "/rec/linked")
	if m.SystemID.Valid || m.TalkgroupID.Valid {
		t.Errorf("monitor links = %+v %+v, want both cleared", m.SystemID, m.TalkgroupID)
	}
	if reload.n != 1 || !sink.sawTopic("dirmonitors.updated") {
		t.Errorf("reloads = %d, dirmonitors.updated sent = %v; want one reload and the event", reload.n, sink.sawTopic("dirmonitors.updated"))
	}
}

func TestTalkgroupsDelete_UnlinksItsMonitorsAndReloadsThem(t *testing.T) {
	ops, q, sys, tgLinked, _, reload, _ := linkedFixture(t)
	if _, err := ops.TalkgroupsDelete(context.Background(), params(t, map[string]any{"ids": []int64{tgLinked}}), 1); err != nil {
		t.Fatalf("TalkgroupsDelete: %v", err)
	}
	m := monitorByDir(t, q, "/rec/linked")
	if m.TalkgroupID.Valid || !m.SystemID.Valid || m.SystemID.Int64 != sys {
		t.Errorf("monitor links = %+v %+v, want the talkgroup cleared and the system kept", m.SystemID, m.TalkgroupID)
	}
	if reload.n != 1 {
		t.Errorf("reloads = %d, want 1", reload.n)
	}
}

func TestTalkgroupsDelete_LeavesMonitorsAloneWhenNoneLinked(t *testing.T) {
	ops, _, _, _, tgFree, reload, sink := linkedFixture(t)
	if _, err := ops.TalkgroupsDelete(context.Background(), params(t, map[string]any{"id": tgFree}), 1); err != nil {
		t.Fatalf("TalkgroupsDelete: %v", err)
	}
	if reload.n != 0 || sink.sawTopic("dirmonitors.updated") {
		t.Errorf("reloads = %d, event sent = %v; an unlinked delete should not restart the monitors", reload.n, sink.sawTopic("dirmonitors.updated"))
	}
}

func TestTalkgroupsDelete_RequestChecksUnchanged(t *testing.T) {
	ops, _, _, _, _, _, _ := linkedFixture(t)
	cases := map[string]any{
		"invalid request body": "not an object", "id is required": map[string]any{},
		"talkgroup not found": map[string]any{"id": 999},
	}
	for want, body := range cases {
		_, err := ops.TalkgroupsDelete(context.Background(), params(t, body), 1)
		if err == nil || err.Error() != want {
			t.Errorf("TalkgroupsDelete(%v) error = %v, want %q", body, err, want)
		}
	}
}

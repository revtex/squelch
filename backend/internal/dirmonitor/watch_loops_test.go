package dirmonitor

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/revtex/squelch/internal/db"
	"github.com/revtex/squelch/internal/dirmonitor/status"
)

// loopService is a Service with a status tracker and a database, so a test
// can read what each file came to.
func loopService(t *testing.T) *Service {
	t.Helper()
	_, q := newWatcherTestDB(t)
	processor, _ := newWatcherProcessor(t)
	return NewService(Deps{Queries: q, Processor: processor})
}

// runLoop runs one monitor's goroutine until the test ends, and returns
// when the goroutine has stopped.
func runLoop(t *testing.T, s *Service, dw db.Dirmonitor) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.runDirMonitor(ctx, dw)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
}

// waitStatus polls the monitor's status until ok holds.
func waitStatus(t *testing.T, s *Service, id int64, ok func(status.Snapshot) bool) status.Snapshot {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for {
		snap, _ := s.Status(id)
		if ok(snap) {
			return snap
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out; last status %+v", snap)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func lastFileIs(path string) func(status.Snapshot) bool {
	return func(s status.Snapshot) bool { return s.LastFile == path }
}

// tooSmall writes a file the size check refuses, so handling it touches no database.
func tooSmall(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("tiny"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// pollingMonitor scans every minPollIntervalMs, the fastest polling allowed.
func pollingMonitor(dir string) db.Dirmonitor {
	return db.Dirmonitor{ID: 1, Directory: dir, Type: "generic", UsePolling: 1, Delay: sql.NullInt64{Int64: minPollIntervalMs, Valid: true}}
}

// twoScans is long enough for the poller to scan at least twice.
const twoScans = 2*minPollIntervalMs*time.Millisecond + 100*time.Millisecond

// Polling handles each file once, forgets a file once it is gone, and
// handles it again if it comes back.
func TestPolling_EachFileOnceUntilItGoes(t *testing.T) {
	dir := t.TempDir()
	s := loopService(t)
	runLoop(t, s, pollingMonitor(dir))
	waitStatus(t, s, 1, func(s status.Snapshot) bool { return s.State == status.Polling })

	a, b := filepath.Join(dir, "a.mp3"), filepath.Join(dir, "b.mp3")
	tooSmall(t, a)
	snap := waitStatus(t, s, 1, lastFileIs(a))
	if snap.LastResult != "skipped: the audio file is too small to be a call" {
		t.Errorf("result = %q", snap.LastResult)
	}
	tooSmall(t, b)
	waitStatus(t, s, 1, lastFileIs(b))
	time.Sleep(twoScans) // a and b are not handled again
	if snap, _ := s.Status(1); snap.LastFile != b {
		t.Fatalf("a file was handled twice: last file %q", snap.LastFile)
	}

	if err := os.Remove(a); err != nil {
		t.Fatal(err)
	}
	time.Sleep(twoScans) // a scan without a, so it is forgotten
	tooSmall(t, a)
	waitStatus(t, s, 1, lastFileIs(a))
}

// A folder that can't be read is reported while polling goes on, and the
// report clears once the folder can be read.
func TestPolling_ReportsAndClearsAnUnreadableFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "later")
	s := loopService(t)
	runLoop(t, s, pollingMonitor(dir))
	snap := waitStatus(t, s, 1, func(s status.Snapshot) bool { return s.Error != "" })
	if snap.State != status.Polling || !strings.HasPrefix(snap.Error, "cannot read the folder: ") {
		t.Fatalf("status = %+v", snap)
	}
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	waitStatus(t, s, 1, func(s status.Snapshot) bool { return s.Error == "" })
}

// fsnotify handles a new file once its writer has been quiet for the debounce.
func TestFsnotify_HandlesANewFile(t *testing.T) {
	dir := t.TempDir()
	s := loopService(t)
	runLoop(t, s, db.Dirmonitor{ID: 1, Directory: dir, Type: "generic"})
	waitStatus(t, s, 1, func(s status.Snapshot) bool { return s.State == status.Watching })
	path := filepath.Join(dir, "a.mp3")
	start := time.Now()
	tooSmall(t, path)
	waitStatus(t, s, 1, lastFileIs(path))
	if waited := time.Since(start); waited < minDebounceMs*time.Millisecond {
		t.Errorf("handled after %v, before the %d ms debounce", waited, minDebounceMs)
	}
}

// A monitor that can't watch its folder stops, says why, and logs it.
func TestFsnotify_MissingFolderStopsTheMonitor(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing")
	s := loopService(t)
	s.runDirMonitor(context.Background(), db.Dirmonitor{ID: 1, Directory: dir, Type: "generic"})
	snap, _ := s.Status(1)
	if snap.State != status.Stopped || !strings.HasPrefix(snap.Error, "cannot watch the folder: ") {
		t.Fatalf("status = %+v", snap)
	}
	logs, err := s.queries.CountLogsSince(context.Background(), 0)
	if err != nil || logs != 1 {
		t.Fatalf("logs = %d, err = %v; want the stop logged once", logs, err)
	}
}

// What came of a file names whether the monitor's mask matched it.
func TestHandleFile_ResultNamesTheMask(t *testing.T) {
	for _, tc := range []struct{ mask, want string }{
		{"#TG", ", mask matched"},
		{"#SYS_#TG", ", mask did not match"},
	} {
		t.Run(tc.mask, func(t *testing.T) {
			dir := t.TempDir()
			s := loopService(t)
			path := filepath.Join(dir, "123.mp3")
			if err := os.WriteFile(path, fakeAudioData(), 0o644); err != nil {
				t.Fatal(err)
			}
			dw := db.Dirmonitor{ID: 1, Directory: dir, Type: "generic", Mask: sql.NullString{String: tc.mask, Valid: true}}
			s.handleFile(context.Background(), dw, path)
			snap, _ := s.Status(1)
			if !strings.HasSuffix(snap.LastResult, tc.want) {
				t.Errorf("result = %q, want it to end %q", snap.LastResult, tc.want)
			}
		})
	}
}

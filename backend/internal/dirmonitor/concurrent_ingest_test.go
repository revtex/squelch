package dirmonitor

// Trunk Recorder writes a call's audio and then its sidecar, and the watcher's wait for each
// file ends on its own goroutine, so one call is handled twice at once. Two calls on a
// Talkgroup nobody has seen yet can also arrive together. These tests run such handlings side
// by side and check that every call is stored once and that none fails.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/revtex/squelch/internal/db"
)

// rounds is how many times each test races; one round seldom loses the race.
const rounds = 25

// safeBuffer is a log sink the handlers' goroutines can share.
type safeBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *safeBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *safeBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// captureErrors sends warnings and errors to a buffer until the test ends.
func captureErrors(t *testing.T) *safeBuffer {
	t.Helper()
	buf := &safeBuffer{}
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(buf, &slog.HandlerOptions{Level: slog.LevelWarn})))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return buf
}

// raceSetup is a Trunk Recorder monitor on an empty database that creates Systems and
// Talkgroups as calls name them.
type raceSetup struct {
	svc      *Service
	q        *db.Queries
	dw       db.Dirmonitor
	notifier *recordingNotifier
}

func newRaceSetup(t *testing.T) raceSetup {
	t.Helper()
	ctx := context.Background()
	// A file, as the server uses: an in-memory database is private to each connection, and
	// handlers running at once use several.
	sqlDB, err := db.Open(filepath.Join(t.TempDir(), "squelch.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	q := db.New(sqlDB)
	for k, v := range map[string]string{"autoPopulateSystems": "true", "audioConversion": "0"} {
		if err := q.UpsertSetting(ctx, db.UpsertSettingParams{Key: k, Value: v}); err != nil {
			t.Fatal(err)
		}
	}
	processor, _ := newWatcherProcessor(t)
	notifier := &recordingNotifier{}
	svc := NewService(Deps{Queries: q, Processor: processor, Notifier: notifier})
	dw := db.Dirmonitor{ID: 1, Directory: t.TempDir(), Type: "trunk-recorder"}
	return raceSetup{svc: svc, q: q, dw: dw, notifier: notifier}
}

// writeCall writes one Trunk Recorder call, its audio and then its sidecar, labelled with
// systemLabel and on talkgroup tg, and returns both paths.
func (r raceSetup) writeCall(t *testing.T, stem, systemLabel string, start, tg int64) (string, string) {
	t.Helper()
	fields := map[string]any{}
	if err := json.Unmarshal(trSidecar(start, 4001, 0), &fields); err != nil {
		t.Fatal(err)
	}
	fields["talkgroup"], fields["short_name"] = tg, systemLabel
	sidecar, _ := json.Marshal(fields)
	audioPath := filepath.Join(r.dw.Directory, stem+".mp3")
	jsonPath := filepath.Join(r.dw.Directory, stem+".json")
	for path, content := range map[string][]byte{audioPath: fakeAudioData(), jsonPath: sidecar} {
		if err := os.WriteFile(path, content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return audioPath, jsonPath
}

// handleTogether handles every path at the same moment and waits for all of them.
func (r raceSetup) handleTogether(paths ...string) {
	start := make(chan struct{})
	var wg sync.WaitGroup
	for _, p := range paths {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			r.svc.handleFile(context.Background(), r.dw, p)
		}()
	}
	close(start)
	wg.Wait()
}

// countCalls is how many Calls are stored.
func (r raceSetup) countCalls(t *testing.T) int {
	t.Helper()
	n, err := r.q.CountCalls(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return int(n)
}

// wantNoErrors fails the test on any warning or error that was logged.
func wantNoErrors(t *testing.T, logged string) {
	t.Helper()
	if strings.TrimSpace(logged) != "" {
		t.Errorf("logged while ingesting:\n%s", logged)
	}
}

func TestTrunkRecorderPairHandledTogetherIsOneCall(t *testing.T) {
	logged := captureErrors(t)
	r := newRaceSetup(t)
	for i := range int64(rounds) {
		audioPath, jsonPath := r.writeCall(t, fmt.Sprintf("call-%d", i), "county", 1700000000+i*60, 3000+i)
		r.handleTogether(audioPath, jsonPath)
	}
	if got := r.countCalls(t); got != rounds {
		t.Errorf("stored %d calls, want %d", got, rounds)
	}
	if got := len(r.notifier.events); got != rounds {
		t.Errorf("forwarded %d calls, want %d", got, rounds)
	}
	wantNoErrors(t, logged.String())
}

func TestTwoCallsOnANewTalkgroupTogetherAreBothStored(t *testing.T) {
	logged := captureErrors(t)
	r := newRaceSetup(t)
	for i := range int64(rounds) {
		label := fmt.Sprintf("system-%d", i)
		_, first := r.writeCall(t, fmt.Sprintf("a-%d", i), label, 1700000000+i*60, 4000+i)
		_, second := r.writeCall(t, fmt.Sprintf("b-%d", i), label, 1700000030+i*60, 4000+i)
		r.handleTogether(first, second)
	}
	if got := r.countCalls(t); got != 2*rounds {
		t.Errorf("stored %d calls, want %d", got, 2*rounds)
	}
	systems, err := r.q.ListSystems(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(systems) != rounds {
		t.Errorf("created %d systems for %d labels", len(systems), rounds)
	}
	wantNoErrors(t, logged.String())
}

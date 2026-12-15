package admin

// The transcription job list, the recorder that writes it, and retry.

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/revtex/squelch/internal/db"
)

// fakeTranscriber stands in for the live pool. Retry runs on the background
// hand-over goroutine, so retried is guarded; gate, when set, holds each
// Retry until the test lets it through.
type fakeTranscriber struct {
	enabled bool
	minMs   int64
	gate    chan struct{}

	mu      sync.Mutex
	retried []string
}

func (f *fakeTranscriber) Reload(bool, string, string, string, bool) bool { return true }
func (f *fakeTranscriber) Enabled() bool                                  { return f.enabled }
func (f *fakeTranscriber) BaseURL() string                                { return "" }
func (f *fakeTranscriber) Model() string                                  { return "ggml-base" }
func (f *fakeTranscriber) QueueDepth() int                                { return 0 }
func (f *fakeTranscriber) Workers() int                                   { return 2 }
func (f *fakeTranscriber) MinDurationMs() int64                           { return f.minMs }
func (f *fakeTranscriber) SetMinDurationMs(ms int64)                      { f.minMs = ms }
func (f *fakeTranscriber) Retry(_ context.Context, _ int64, path string) error {
	if f.gate != nil {
		<-f.gate
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.retried = append(f.retried, path)
	return nil
}

func (f *fakeTranscriber) retriedPaths() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.retried...)
}

// waitForRetryHandover waits until a retry's background hand-over is done.
func waitForRetryHandover(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for retryHandover.Load() {
		if time.Now().After(deadline) {
			t.Fatal("the retry hand-over never finished")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// pointAtWhisper sets transcriptionUrl to a go-whisper stand-in.
func pointAtWhisper(t *testing.T, q *db.Queries, url string) {
	t.Helper()
	if err := q.UpsertSetting(context.Background(), db.UpsertSettingParams{Key: "transcriptionUrl", Value: url}); err != nil {
		t.Fatal(err)
	}
}

func TestTranscriptionJobs_HistoryStatsAndRetry(t *testing.T) {
	o, q := newTestOperations(t, "")
	fake := &fakeTranscriber{enabled: false}
	o.Deps.TranscriberReload = fake
	o.Deps.RecordingsDir = "/rec"
	sysID := createSystem(t, o, 1, "Lake")
	tgID := createTalkgroup(t, o, sysID, 101, "LC FD Disp")
	now := time.Now().Unix()
	call := func(name string, dur int64) int64 {
		id, err := q.CreateCall(context.Background(), db.CreateCallParams{
			AudioPath: "x/" + name, AudioName: name, AudioType: "audio/mp4", DateTime: now,
			Duration: sql.NullInt64{Int64: dur, Valid: true}, SystemID: sysID, TalkgroupID: sql.NullInt64{Int64: tgID, Valid: true},
		})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	a, b, c := call("a.m4a", 6000), call("b.m4a", 900), call("c.m4a", 4000)

	rec := TranscriptionJobRecorder{Queries: q}
	rec.Queued(context.Background(), a, "ggml-base")
	rec.Finished(context.Background(), a, 1800, nil)
	rec.Skipped(context.Background(), b, "ggml-base", "shorter than 1.0 s")
	rec.Queued(context.Background(), c, "ggml-base")
	rec.Finished(context.Background(), c, 30000, fmt.Errorf("go-whisper request: context deadline exceeded"))

	res, err := o.TranscriptionJobs(context.Background(), params(t, map[string]any{"status": "failed"}), 1)
	if err != nil {
		t.Fatal(err)
	}
	failed := res.([]map[string]any)
	if len(failed) != 1 || failed[0]["callId"] != c || failed[0]["error"] != "sidecar timed out" || failed[0]["talkgroupLabel"] != "LC FD Disp" || failed[0]["systemLabel"] != "Lake" {
		t.Errorf("failed jobs = %v", failed)
	}
	res, err = o.TranscriptionJobs(context.Background(), nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	if all := res.([]map[string]any); len(all) != 3 {
		t.Errorf("all jobs = %d", len(all))
	}

	stats, err := o.TranscriptionStats(context.Background(), nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	st := stats.(map[string]any)
	if st["failed24h"] != int64(1) || st["skipped24h"] != int64(1) || st["calls24h"] != int64(3) || st["queued"] != int64(0) {
		t.Errorf("stats = %v", st)
	}

	// Retry needs transcription on; then it hands the file to the pool.
	if _, err := o.TranscriptionRetry(context.Background(), params(t, map[string]any{"callId": c}), 1); err == nil || !strings.Contains(err.Error(), "off") {
		t.Errorf("retry while off: %v", err)
	}
	fake.enabled = true
	srv := whisperStub(t)
	defer srv.Close()
	pointAtWhisper(t, q, srv.URL)
	res, err = o.TranscriptionRetry(context.Background(), params(t, map[string]any{"callIds": []int64{c, 99999}}), 1)
	if err != nil {
		t.Fatal(err)
	}
	waitForRetryHandover(t)
	if paths := fake.retriedPaths(); res.(map[string]any)["retried"] != 1 || len(paths) != 1 || paths[0] != "/rec/x/c.m4a" {
		t.Errorf("retry = %v, paths %v", res, paths)
	}
	if msg := lastLogMessage(t, o); !strings.HasSuffix(msg, "1 transcription retried by user #1") {
		t.Errorf("audit = %q", msg)
	}

	// The minimum length setting reaches the pool and is range-checked.
	if _, err := o.ConfigUpdate(context.Background(), params(t, map[string]any{"settings": []map[string]string{{"key": "transcriptionMinDurationMs", "value": "1500"}}}), 1); err != nil {
		t.Fatal(err)
	}
	if fake.minMs != 1500 {
		t.Errorf("min duration not applied: %d", fake.minMs)
	}
	if _, err := o.ConfigUpdate(context.Background(), params(t, map[string]any{"settings": []map[string]string{{"key": "transcriptionMinDurationMs", "value": "999999"}}}), 1); err == nil {
		t.Error("out-of-range minimum was accepted")
	}
}

func TestTranscriptionJobRecorder_AnnouncesEachChange(t *testing.T) {
	o, q := newTestOperations(t, "")
	sink := &recordingSink{}
	sysID := createSystem(t, o, 1, "Lake")
	tgID := createTalkgroup(t, o, sysID, 101, "Disp")
	callID, err := q.CreateCall(context.Background(), db.CreateCallParams{
		AudioPath: "x/r.m4a", AudioName: "r.m4a", AudioType: "audio/mp4",
		DateTime: time.Now().Unix(), Duration: sql.NullInt64{Int64: 4000, Valid: true},
		SystemID: sysID, TalkgroupID: sql.NullInt64{Int64: tgID, Valid: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	rec := TranscriptionJobRecorder{Queries: q, Events: sink}
	rec.Queued(context.Background(), callID, "ggml-base")
	rec.Finished(context.Background(), callID, 300, nil)
	if got := len(sink.topics); got != 2 {
		t.Fatalf("expected 2 events, got %d: %v", got, sink.topics)
	}
	if !sink.sawTopic("transcription.jobs.updated") {
		t.Fatalf("expected transcription.jobs.updated, got %v", sink.topics)
	}
	job, err := q.GetTranscriptionJob(context.Background(), callID)
	if err != nil || job.Status != "done" {
		t.Fatalf("job = %+v, err = %v", job, err)
	}
}

// retryCalls makes n calls to retry.
func retryCalls(t *testing.T, o *Operations, q *db.Queries, n int) []int64 {
	t.Helper()
	sysID := createSystem(t, o, 1, "Lake")
	tgID := createTalkgroup(t, o, sysID, 101, "Disp")
	ids := make([]int64, 0, n)
	for i := 0; i < n; i++ {
		id, err := q.CreateCall(context.Background(), db.CreateCallParams{
			AudioPath: fmt.Sprintf("x/%d.m4a", i), AudioName: "c.m4a", AudioType: "audio/mp4",
			DateTime: time.Now().Unix(), Duration: sql.NullInt64{Int64: 4000, Valid: true},
			SystemID: sysID, TalkgroupID: sql.NullInt64{Int64: tgID, Valid: true},
		})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	return ids
}

// A retry while go-whisper is down queues nothing: the calls would only fail
// again, and the admin is told why instead.
func TestTranscriptionRetry_RefusedWhileTheSidecarIsDown(t *testing.T) {
	o, q := newTestOperations(t, "")
	fake := &fakeTranscriber{enabled: true}
	o.Deps.TranscriberReload = fake
	ids := retryCalls(t, o, q, 3)
	down := httptest.NewServer(http.NotFoundHandler())
	down.Close() // nothing listens here now
	pointAtWhisper(t, q, down.URL)

	_, err := o.TranscriptionRetry(context.Background(), params(t, map[string]any{"callIds": ids}), 1)
	if err == nil || !strings.Contains(err.Error(), "nothing was queued") {
		t.Fatalf("retry with the sidecar down: %v", err)
	}
	if retryHandover.Load() {
		t.Error("a refused retry left the hand-over marked as running")
	}
	if got := fake.retriedPaths(); len(got) != 0 {
		t.Errorf("calls were queued anyway: %v", got)
	}
}

// The reply comes back while the calls are still being handed over, and a
// second retry is turned away until the first is done.
func TestTranscriptionRetry_AnswersBeforeTheHandOverFinishes(t *testing.T) {
	o, q := newTestOperations(t, "")
	fake := &fakeTranscriber{enabled: true, gate: make(chan struct{})}
	o.Deps.TranscriberReload = fake
	// Let the hand-over finish even if the test fails first, so it cannot
	// leave the next retry test facing "still being queued".
	var openGate sync.Once
	letThrough := func() { openGate.Do(func() { close(fake.gate) }) }
	t.Cleanup(func() { letThrough(); waitForRetryHandover(t) })
	srv := whisperStub(t)
	defer srv.Close()
	pointAtWhisper(t, q, srv.URL)
	ids := retryCalls(t, o, q, 20)

	done := make(chan error, 1)
	go func() {
		res, err := o.TranscriptionRetry(context.Background(), params(t, map[string]any{"callIds": ids}), 1)
		if err == nil && res.(map[string]any)["retried"] != 20 {
			err = fmt.Errorf("retried = %v", res)
		}
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the retry waited for the hand-over before answering")
	}

	if _, err := o.TranscriptionRetry(context.Background(), params(t, map[string]any{"callIds": ids}), 1); err == nil || !strings.Contains(err.Error(), "still being queued") {
		t.Errorf("second retry during the hand-over: %v", err)
	}

	letThrough()
	waitForRetryHandover(t)
	if got := fake.retriedPaths(); len(got) != 20 {
		t.Errorf("handed over %d calls, want 20", len(got))
	}
}

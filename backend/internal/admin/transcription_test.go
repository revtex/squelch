package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/revtex/squelch/internal/db"
)

// Admin transcription calls share the hardened outbound client: a redirect
// from the configured go-whisper URL is not followed to another target.
func TestTranscriptionModels_DoesNotFollowRedirects(t *testing.T) {
	internal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"secret":"internal-only"}`))
	}))
	defer internal.Close()
	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, internal.URL+"/metadata", http.StatusFound)
	}))
	defer redirector.Close()

	o, q := newTestOperations(t, "")
	if err := q.UpsertSetting(context.Background(), db.UpsertSettingParams{Key: "transcriptionUrl", Value: redirector.URL}); err != nil {
		t.Fatal(err)
	}
	got, err := o.TranscriptionModels(context.Background(), nil, 1)
	if err == nil {
		t.Fatalf("redirect was followed; returned %s", got)
	}
}

// whisperStub answers like go-whisper: a model list with a Server header,
// and a streamed model download that reports progress before it is done.
func whisperStub(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/whisper/model", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Server", "go-whisper/0.9.2")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"object":"list","models":[{"id":"ggml-base.en","object":"model","path":"ggml-base.en.bin","created":1},{"id":"ggml-small.en-tdrz","object":"model","path":"x","created":2}]}`))
	})
	mux.HandleFunc("POST /api/whisper/model", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Model string }
		_ = json.NewDecoder(r.Body).Decode(&body)
		if r.Header.Get("Accept") != "text/event-stream" {
			t.Errorf("download did not ask for a progress stream")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fl, _ := w.(http.Flusher)
		_, _ = fmt.Fprint(w, "event: progress\ndata: {\"current\": 10, \"total\": 100, \"percent\": 10}\n\n")
		fl.Flush()
		_, _ = fmt.Fprintf(w, "event: done\ndata: {\"id\":%q,\"object\":\"model\"}\n\n", body.Model)
	})
	return httptest.NewServer(mux)
}

func TestTranscriptionTest_ReportsVersionModelsAndAudits(t *testing.T) {
	srv := whisperStub(t)
	defer srv.Close()
	o, _ := newTestOperations(t, "")

	res, err := o.TranscriptionTest(context.Background(), params(t, map[string]any{"url": srv.URL + "/"}), 1)
	if err != nil {
		t.Fatal(err)
	}
	got := res.(map[string]any)
	if got["ok"] != true || got["version"] != "0.9.2" || got["models"] != 2 {
		t.Errorf("test = %v", got)
	}
	if msg := lastLogMessage(t, o); !strings.Contains(msg, "tested by user #1: ok (") || !strings.Contains(msg, "2 models, go-whisper 0.9.2)") {
		t.Errorf("audit = %q", msg)
	}

	// A dead address fails in words, not a Go error string.
	res, err = o.TranscriptionTest(context.Background(), params(t, map[string]any{"url": "http://127.0.0.1:1"}), 1)
	if err != nil {
		t.Fatal(err)
	}
	got = res.(map[string]any)
	if got["ok"] != false || got["error"] != "nothing is listening at that address" {
		t.Errorf("dead test = %v", got)
	}
}

func TestTranscriptionDownload_StreamsProgressThenDone(t *testing.T) {
	srv := whisperStub(t)
	defer srv.Close()
	o, q := newTestOperations(t, "")
	sink := &recordingSink{}
	o.Events = sink
	if err := q.UpsertSetting(context.Background(), db.UpsertSettingParams{Key: "transcriptionUrl", Value: srv.URL}); err != nil {
		t.Fatal(err)
	}

	res, err := o.TranscriptionDownload(context.Background(), params(t, map[string]any{"model": "ggml-small.en-tdrz"}), 1)
	if err != nil {
		t.Fatal(err)
	}
	if res.(map[string]any)["started"] != true {
		t.Fatalf("download = %v", res)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !sink.sawTopic("transcription.download.done") && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if !sink.sawTopic("transcription.download.progress") || !sink.sawTopic("transcription.download.done") {
		t.Errorf("events = %v", sink.topics)
	}
	if len(downloadsSnapshot()) != 0 {
		t.Errorf("download still listed after it finished: %v", downloadsSnapshot())
	}
	models, err := o.TranscriptionModels(context.Background(), nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got := models.(map[string]any)["models"].([]whisperModel); len(got) != 2 || got[0].ID != "ggml-base.en" {
		t.Errorf("models = %+v", got)
	}

	// The model in use cannot be deleted while transcription is on.
	for k, v := range map[string]string{"transcriptionModel": "ggml-base.en", "transcriptionEnabled": "true"} {
		_ = q.UpsertSetting(context.Background(), db.UpsertSettingParams{Key: k, Value: v})
	}
	if _, err := o.TranscriptionDelete(context.Background(), params(t, map[string]any{"id": "ggml-base.en"}), 1); err == nil || !strings.Contains(err.Error(), "in use") {
		t.Errorf("delete of the active model: %v", err)
	}
}

// TestParseModelList_BothShapes: deployed go-whisper answers with a bare
// array, its API doc with an object; anything else is not a model list.
func TestParseModelList_BothShapes(t *testing.T) {
	bare := `[{"id":"ggml-large-v3-turbo","object":"model","path":"ggml-large-v3-turbo.bin","created":1776783926,"owned_by":"whisper"}]`
	if got, ok := parseModelList([]byte(bare)); !ok || len(got) != 1 || got[0].ID != "ggml-large-v3-turbo" {
		t.Errorf("bare array = %+v, %v", got, ok)
	}
	wrapped := `{"object":"list","models":[{"id":"ggml-base.en"}]}`
	if got, ok := parseModelList([]byte(wrapped)); !ok || len(got) != 1 || got[0].ID != "ggml-base.en" {
		t.Errorf("wrapped = %+v, %v", got, ok)
	}
	for _, empty := range []string{`[]`, `{"object":"list","models":[]}`} {
		if got, ok := parseModelList([]byte(empty)); !ok || got == nil || len(got) != 0 {
			t.Errorf("%s = %+v, %v", empty, got, ok)
		}
	}
	for _, bad := range []string{`{"error":"nope"}`, `<html>`, `"text"`, `{}`} {
		if _, ok := parseModelList([]byte(bad)); ok {
			t.Errorf("%s parsed as a model list", bad)
		}
	}
}

// TestTranscriptionModels_BareArrayAndReadableError: the op works against a
// sidecar that answers with a bare array, and a failure reaches the admin as
// a UserError that names the reason.
func TestTranscriptionModels_BareArrayAndReadableError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":"ggml-large-v3-turbo","object":"model","path":"ggml-large-v3-turbo.bin"}]`))
	}))
	defer srv.Close()
	o, q := newTestOperations(t, "")
	_ = q.UpsertSetting(context.Background(), db.UpsertSettingParams{Key: "transcriptionUrl", Value: srv.URL})
	res, err := o.TranscriptionModels(context.Background(), nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got := res.(map[string]any)["models"].([]whisperModel); len(got) != 1 || got[0].ID != "ggml-large-v3-turbo" {
		t.Errorf("models = %+v", got)
	}

	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<html>`))
	}))
	defer bad.Close()
	_ = q.UpsertSetting(context.Background(), db.UpsertSettingParams{Key: "transcriptionUrl", Value: bad.URL})
	_, err = o.TranscriptionModels(context.Background(), nil, 1)
	var ue UserError
	if !errors.As(err, &ue) || !strings.Contains(err.Error(), "not a go-whisper model list") {
		t.Errorf("err = %#v", err)
	}
}

func TestPlainJobError_UnreachableHost(t *testing.T) {
	err := errors.New(`go-whisper request: Post "http://192.168.101.11:8081/api/whisper/transcribe": dial tcp 192.168.101.11:8081: connect: no route to host`)
	if got := plainJobError(err); got != "sidecar host unreachable" {
		t.Errorf("plainJobError = %q", got)
	}
	if got := plainNetError(err); got != "the host is unreachable" {
		t.Errorf("plainNetError = %q", got)
	}
}

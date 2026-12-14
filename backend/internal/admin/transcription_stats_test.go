package admin

import (
	"context"
	"testing"
)

// A fresh install has no transcription jobs yet. SUM over no rows is NULL in
// SQLite, so the job counts must still come back as zeros, not a scan error.
func TestTranscriptionStats_NoJobsYet(t *testing.T) {
	o, _ := newTestOperations(t, "")

	stats, err := o.TranscriptionStats(context.Background(), nil, 1)
	if err != nil {
		t.Fatalf("stats with no jobs: %v", err)
	}
	st := stats.(map[string]any)
	if st["queued"] != int64(0) || st["failed24h"] != int64(0) || st["skipped24h"] != int64(0) {
		t.Errorf("stats = %v", st)
	}
}

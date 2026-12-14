package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/revtex/squelch/internal/admin"
	"github.com/revtex/squelch/internal/audio"
	"github.com/revtex/squelch/internal/db"
	"github.com/revtex/squelch/internal/downstream"
	"github.com/revtex/squelch/internal/ws"
)

// consumeTranscriptionResults reads completed transcription jobs, stores them
// in the database, and broadcasts TRN events to WebSocket clients.
func consumeTranscriptionResults(ctx context.Context, queries *db.Queries, hub *ws.Hub, mgr *audio.TranscriberManager) {
	t := transcriptionStore{queries: queries, hub: hub, mgr: mgr,
		recorder: admin.TranscriptionJobRecorder{Queries: queries, Events: hub}}
	for {
		select {
		case <-ctx.Done():
			return
		case res, ok := <-mgr.Results():
			if !ok {
				return
			}
			t.finished(ctx, res)
		}
	}
}

// transcriptionStore keeps finished transcriptions and tells the clients allowed to hear
// the call.
type transcriptionStore struct {
	queries  *db.Queries
	hub      *ws.Hub
	mgr      *audio.TranscriberManager
	recorder admin.TranscriptionJobRecorder
}

// finished records the job's end, then stores a successful result and broadcasts it.
func (t transcriptionStore) finished(ctx context.Context, res audio.TranscriptionJobResult) {
	t.recorder.Finished(ctx, res.CallID, res.DurationMs, res.Err)
	if res.Err != nil {
		slog.Error("transcription failed", "call_id", res.CallID, "error", res.Err)
		return
	}
	if !t.store(ctx, res) {
		return
	}
	slog.Info("transcription stored", "call_id", res.CallID, "language", res.Result.Language, "segments", len(res.Result.Segments))
	// Broadcast TRN to the clients allowed to receive this call. If
	// the call can't be loaded its grants are unknown, so skip the
	// broadcast rather than sending it to everyone.
	call, err := t.queries.GetCall(ctx, res.CallID)
	if err != nil {
		slog.Error("transcription: call lookup failed; not broadcasting", "call_id", res.CallID, "error", err)
		return
	}
	t.hub.BroadcastTRN(res.CallID, call.SystemID, call.TalkgroupID.Int64, res.Result.Text, res.Result.Segments)
}

// store saves a transcription, with its segments as JSON. It logs and returns false on
// failure.
func (t transcriptionStore) store(ctx context.Context, res audio.TranscriptionJobResult) bool {
	var segmentsJSON sql.NullString
	if len(res.Result.Segments) > 0 {
		raw, err := json.Marshal(res.Result.Segments)
		if err != nil {
			slog.Error("transcription: failed to marshal segments", "call_id", res.CallID, "error", err)
			return false
		}
		segmentsJSON = sql.NullString{String: string(raw), Valid: true}
	}
	_, err := t.queries.CreateTranscription(ctx, db.CreateTranscriptionParams{
		CallID:     res.CallID,
		Text:       res.Result.Text,
		Segments:   segmentsJSON,
		Language:   sql.NullString{String: res.Result.Language, Valid: res.Result.Language != ""},
		Model:      sql.NullString{String: t.mgr.Model(), Valid: true},
		DurationMs: sql.NullInt64{Int64: res.DurationMs, Valid: true},
		CreatedAt:  time.Now().Unix(),
	})
	if err != nil {
		slog.Error("transcription: failed to store", "call_id", res.CallID, "error", err)
		return false
	}
	return true
}

// callFanout tells every forwarding service about an accepted call.
type callFanout []interface{ Notify(downstream.CallEvent) }

func (f callFanout) Notify(event downstream.CallEvent) {
	for _, n := range f {
		n.Notify(event)
	}
}

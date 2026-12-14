package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/revtex/squelch/internal/admin"
	"github.com/revtex/squelch/internal/dirmonitor"
	"github.com/revtex/squelch/internal/trmqtt"
	"github.com/revtex/squelch/internal/ws"
)

// The services that start after the WebSocket hub, because they report to it.

// startAuditPruning keeps the audit trail and the transcription job history to their
// retention: pruned at startup, then once a day.
func (s *server) startAuditPruning(ctx context.Context) {
	prune := func(ctx context.Context) {
		admin.PruneAuditTrail(ctx, s.deps.Queries)
		admin.PruneTranscriptionJobs(ctx, s.deps.Queries)
	}
	go func() {
		prune(ctx)
		every(ctx, 24*time.Hour, prune)
	}()
}

// startTranscriptionRecovery gives the job history the hub, so admin pages hear about each
// job; it is set before anything can hand the transcriber a call. Calls a previous run
// queued but never transcribed are read before anything new is queued, then handed back
// behind live calls; calls that failed because go-whisper was unreachable are retried the
// same way.
func (s *server) startTranscriptionRecovery(ctx context.Context) {
	jobRecorder := admin.TranscriptionJobRecorder{Queries: s.deps.Queries, Events: s.deps.Hub}
	s.transcriber.SetRecorder(jobRecorder)
	recovery := admin.TranscriptionRecovery{
		Queries:       s.deps.Queries,
		Transcriber:   s.transcriber,
		Recorder:      jobRecorder,
		RecordingsDir: s.cfg.RecordingsDir,
	}
	stale, err := recovery.Stale(ctx)
	if err != nil {
		slog.Error("transcription: failed to read calls left queued", "error", err)
	}
	go recovery.Run(ctx, stale)
}

// startDirMonitor starts the folder watchers that ingest recordings written there.
func (s *server) startDirMonitor(ctx context.Context) {
	dwService := dirmonitor.NewService(dirmonitor.Deps{Queries: s.deps.Queries, Processor: s.deps.Processor,
		Hub: s.deps.Hub, Notifier: s.deps.DownstreamNotifier, Transcriber: s.transcriber})
	dwService.Start(ctx)
	s.deps.Hub.SetDirMonitorReloader(dwService)
	s.deps.Hub.SetDirMonitorStatus(dwService)
	s.deps.DirMonitorReloader = dwService
}

// startTRMqtt starts the trunk-recorder MQTT subscriber: one autopaho client per
// tr_instances row, with supervised reconnect and an in-memory snapshot. Events fan out to
// admin clients under the tr.* topic names defined on trmqtt.Event.Type.
func (s *server) startTRMqtt(ctx context.Context) {
	trManager := trmqtt.NewManager(s.deps.Queries, s.cfg.EncryptionKey, nil)
	if err := trManager.Start(ctx); err != nil {
		slog.Error("trmqtt: failed to start manager", "error", err)
	}
	s.deps.Hub.SetTRInstanceSync(trManager)
	trEvents, trUnsubscribe := trManager.Subscribe()
	go relayTREvents(ctx, trEvents, trUnsubscribe, s.deps.Hub)
	s.deps.TRMqttManager = trManager
}

// relayTREvents passes trunk-recorder MQTT events to admin clients until ctx ends or the
// subscription closes, then unsubscribes.
func relayTREvents(ctx context.Context, trEvents <-chan trmqtt.Event, trUnsubscribe func(), hub *ws.Hub) {
	defer trUnsubscribe()
	for {
		select {
		case <-ctx.Done():
			return
		case ev, ok := <-trEvents:
			if !ok {
				return
			}
			// Admin event topic is exactly the trmqtt EventType value.
			// Payload includes instance_id/label so the frontend can
			// route to the right per-instance view.
			hub.BroadcastAdminEvent(string(ev.Type), map[string]any{
				"instanceId": ev.InstanceID,
				"label":      ev.Label,
				"payload":    ev.Payload,
				"error":      formatTRMqttErr(ev.Err),
			})
		}
	}
}

// formatTRMqttErr renders a trmqtt event error as a string suitable for
// inclusion in admin events. Returns "" for a nil error so the admin event
// payload omits the field cleanly when JSON-encoded by the hub.
func formatTRMqttErr(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

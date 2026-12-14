package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/revtex/squelch/internal/admin"
	"github.com/revtex/squelch/internal/audio"
	"github.com/revtex/squelch/internal/auth"
	"github.com/revtex/squelch/internal/config"
	"github.com/revtex/squelch/internal/connections"
	"github.com/revtex/squelch/internal/db"
	"github.com/revtex/squelch/internal/dirmonitor"
	"github.com/revtex/squelch/internal/handler/routes"
	streamhandler "github.com/revtex/squelch/internal/handler/stream"
	"github.com/revtex/squelch/internal/middleware"
	"github.com/revtex/squelch/internal/ws"
)

// startAudioServices starts login limits, audio and the transcription manager. Each one
// stops when ctx ends.
func (s *server) startAudioServices(ctx context.Context) {
	s.startLimits(ctx)
	s.startAudio(ctx)
	s.transcriber = audio.NewTranscriberManager(ctx, nil, nil)
	s.deps.Transcriber = s.transcriber
}

// startCallServices applies the transcription minimum, then starts the call pruner and the
// connection history.
func (s *server) startCallServices(ctx context.Context) {
	admin.ApplyTranscriptionMinDuration(ctx, s.deps.Queries, s.transcriber)
	go audio.PruneLoop(ctx, s.deps.Queries, s.cfg.RecordingsDir)
	s.startConnectionHistory(ctx)
}

// startServices starts the rest, in order, and registers the routes. Each one stops when
// ctx ends.
func (s *server) startServices(ctx context.Context) {
	for _, step := range []func(context.Context){
		s.startForwarding, s.startHub, s.startStream, s.startAuditPruning,
		s.startTranscriptionRecovery, s.startDirMonitor, s.startTRMqtt,
	} {
		step(ctx)
	}
	go consumeTranscriptionResults(ctx, s.deps.Queries, s.deps.Hub, s.transcriber)
	routes.RegisterRoutes(s.router, s.deps)
}

// startLimits starts the login rate limiter, with the stored lockout settings.
func (s *server) startLimits(ctx context.Context) {
	s.deps.RateLimiter = auth.NewRateLimiter(ctx)
	admin.ApplyLoginLimits(ctx, s.deps.Queries, s.deps.RateLimiter)
}

// startAudio starts the bounded FFmpeg worker pool, the audio processor and the call pruner.
// Without FFmpeg, audio conversion is switched off in the stored settings.
func (s *server) startAudio(ctx context.Context) {
	s.deps.Processor = audio.NewProcessor(s.cfg.RecordingsDir, audio.NewWorkerPool(ctx))
	if !s.deps.FFmpegAvailable {
		if err := s.deps.Queries.UpsertSetting(ctx, db.UpsertSettingParams{
			Key: "audioConversion", Value: "0",
		}); err != nil {
			slog.Error("failed to force-disable audioConversion", "error", err)
		}
	}
}

// enableTranscription turns on the transcription manager (go-whisper HTTP API,
// hot-reloadable) when the stored settings say so. A go-whisper that is down at startup
// leaves transcription on: calls wait until it answers, as they do when it goes down later.
func (s *server) enableTranscription() {
	ctx := context.Background()
	if s.setting(ctx, "transcriptionEnabled") != "true" {
		return
	}
	s.deps.WhisperAvailable = s.transcriber.Reload(true, s.setting(ctx, "transcriptionUrl"),
		s.setting(ctx, "transcriptionModel"), s.setting(ctx, "transcriptionLanguage"),
		s.setting(ctx, "transcriptionDiarize") == "true")
}

// startConnectionHistory closes the rows a previous run left open, before anything can
// connect, so no live connection's row is swept. An hourly cleanup follows.
func (s *server) startConnectionHistory(ctx context.Context) {
	s.connHistory = connections.NewHistory(s.deps.Queries)
	if err := s.connHistory.CloseStale(ctx); err != nil {
		slog.Error("connections: failed to close stale history rows", "error", err)
	}
	s.connHistory.Prune(ctx)
	go s.connHistory.Run(ctx)
	go every(ctx, time.Hour, s.hourlyCleanup)
}

// hourlyCleanup drops expired refresh tokens, aged-out connection history and expired
// address blocks, and reloads the country database when its file changed.
func (s *server) hourlyCleanup(ctx context.Context) {
	if err := s.deps.Queries.DeleteExpiredRefreshTokens(ctx, time.Now().Unix()); err != nil {
		slog.Error("failed to cleanup expired refresh tokens", "error", err)
	}
	s.connHistory.Prune(ctx)
	s.deps.IPBlocks.Sweep(ctx, s.deps.Queries)
	s.geoDB.ReloadIfChanged()
}

// every runs task each interval until ctx ends.
func every(ctx context.Context, interval time.Duration, task func(context.Context)) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			task(ctx)
		}
	}
}

// startForwarding starts the Downstream and Webhook services; every accepted call goes to
// both. They start before the hub so it can be handed their reloaders.
func (s *server) startForwarding(ctx context.Context) {
	s.downstream.Start(ctx)
	s.webhooks.Start(ctx)
	s.deps.DownstreamReloader = s.downstream
	s.deps.DownstreamNotifier = callFanout{s.downstream, s.webhooks}
}

// startHub starts the WebSocket hub. Every live connection (listener and admin sockets,
// audio streams) reports to the connection registry, for the admin's connection list.
func (s *server) startHub(ctx context.Context) {
	hub := ws.NewHub(s.deps.Queries, config.Version, s.hubDeps())
	s.conns = connections.New()
	s.conns.SetObserver(s.connHistory)
	if s.geoDB != nil {
		s.conns.SetCountryLookup(s.geoDB.Country)
	}
	s.conns.SetOnChange(func() { hub.BroadcastAdminEvent("connections.updated", nil) })
	hub.SetConnections(s.conns)
	go hub.Run(ctx)
	s.deps.Hub = hub
}

func (s *server) hubDeps() ws.HubDeps {
	return ws.HubDeps{
		SQLDB:             s.deps.SQLDB,
		DirMonitorReload:  nil, // set by startDirMonitor
		DownstreamReload:  s.downstream,
		TranscriberReload: s.transcriber,
		FFmpegAvailable:   s.deps.FFmpegAvailable,
		FDKAACAvailable:   s.deps.FDKAACAvailable,
		WhisperAvailable:  s.deps.WhisperAvailable,
		RecordingsDir:     s.cfg.RecordingsDir,
		DBFile:            s.cfg.DBFile,
		EncryptionKey:     s.cfg.EncryptionKey,
		IPBlocks:          s.deps.IPBlocks,
		GeoIP:             s.geoDB,
		LoginLimiter:      s.deps.RateLimiter,
		LegacyUsage:       middleware.DefaultLegacyUsageStore,
		Downstreams:       s.downstream,
		Webhooks:          s.webhooks,
		MaskTester:        dirmonitor.ParseMask,
	}
}

// startStream starts the continuous listener audio stream. Startup shells out to FFmpeg to
// build the silence filler, so a host without a usable encoder simply leaves the endpoint
// answering 503 instead of failing to boot.
func (s *server) startStream(ctx context.Context) {
	streamMgr := streamhandler.NewManager(s.deps.Queries, s.cfg.RecordingsDir)
	streamMgr.SetConnections(s.conns)
	s.deps.StreamManager = streamMgr
	if err := streamMgr.Start(ctx); err != nil {
		slog.Warn("stream: continuous audio stream disabled", "error", err)
		return
	}
	s.deps.Hub.SetCallNotifier(streamMgr.Notify)
	s.deps.Hub.SetSessionRevoker(streamMgr)
	// Lets a stream listener hold a call's now-playing label until its
	// own playback reaches that call, instead of showing it the moment
	// the call arrives — clients run several seconds behind the head.
	streamMgr.SetCuePublisher(s.deps.Hub.SendStreamCue)
}

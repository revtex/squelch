// Package dirmonitor watches the folders Recorders write into and ingests
// each new recording as a Call. This file is the Service: one goroutine per
// active monitor, started, reloaded and stopped together.
package dirmonitor

import (
	"context"
	"fmt"
	"log/slog"
	"runtime"
	"sync"
	"time"

	"github.com/revtex/squelch/internal/db"
	"github.com/revtex/squelch/internal/dirmonitor/status"
	"github.com/revtex/squelch/internal/ingest"
	"github.com/revtex/squelch/internal/ws"
)

// Deps are the services the folder monitors use: the database, and what ingest needs to turn
// a recording into a Call. Hub, Notifier and Transcriber may be nil.
type Deps = ingest.Deps

// Service manages all active DirMonitor watchers.
type Service struct {
	queries  *db.Queries
	hub      *ws.Hub
	ingest   *ingest.Service
	status   *status.Tracker
	claims   claims     // the recordings being handled, so each is handled once
	labelMu  sync.Mutex // one System found or created from a label at a time
	mu       sync.Mutex
	reloadMu sync.Mutex // serialises Reload calls to prevent duplicate goroutine spawning
	appCtx   context.Context
	cancel   context.CancelFunc
	wg       sync.WaitGroup
}

// NewService creates a DirMonitor service.
func NewService(deps Deps) *Service {
	return &Service{queries: deps.Queries, hub: deps.Hub, ingest: ingest.New(deps), status: status.New()}
}

// Status reports what one monitor is doing, or false when it has never run.
func (s *Service) Status(id int64) (status.Snapshot, bool) {
	return s.status.Get(id)
}

// Forget drops a deleted monitor's status.
func (s *Service) Forget(id int64) {
	s.status.Forget(id)
}

// Start loads all active dirmonitor configs from the DB and starts a watcher
// goroutine for each one. The watchers run until ctx is cancelled or Reload
// is called.
func (s *Service) Start(ctx context.Context) {
	childCtx, cancel := context.WithCancel(ctx)

	s.mu.Lock()
	s.appCtx = ctx // remember the long-lived context for Reload
	s.cancel = cancel
	s.mu.Unlock()

	dirmonitors, err := s.queries.ListActiveDirMonitors(childCtx)
	if err != nil {
		slog.Error("dirmonitor: failed to load configs from DB", "error", err)
		cancel()
		return
	}

	slog.Debug("dirmonitor: starting watchers", "count", len(dirmonitors))

	for _, dw := range dirmonitors {
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			s.runDirMonitor(childCtx, dw)
		}()
	}
}

// Reload stops all running watchers and restarts them fresh from the DB.
// This should be called after admin CRUD changes to dirmonitor configs.
// Reload is serialised via reloadMu to prevent concurrent calls from spawning
// duplicate watcher goroutines. It reuses the application-lifetime context
// from the initial Start call rather than accepting a request-scoped context.
func (s *Service) Reload() {
	s.reloadMu.Lock()
	defer s.reloadMu.Unlock()

	s.mu.Lock()
	appCtx := s.appCtx
	s.mu.Unlock()

	if appCtx == nil {
		return
	}
	s.stop()
	s.Start(appCtx)
}

// stop cancels all running watcher goroutines and waits for them to exit.
func (s *Service) stop() {
	s.mu.Lock()
	cancel := s.cancel
	s.cancel = nil
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	s.wg.Wait()
}

// runDirMonitor runs one monitor until ctx ends or its watch fails. It
// recovers from a panic so that a bad file or parser bug cannot kill the
// goroutine permanently.
func (s *Service) runDirMonitor(ctx context.Context, dw db.Dirmonitor) {
	defer recoverWatcher(dw.ID)
	slog.Info("dirmonitor: starting watcher",
		"id", dw.ID,
		"dir", dw.Directory,
		"type", dw.Type,
		"polling", dw.UsePolling == 1,
	)
	s.recordStop(ctx, dw, s.watch(ctx, dw))
	slog.Info("dirmonitor: watcher stopped", "id", dw.ID)
}

// recoverWatcher logs a panic in a monitor's goroutine, with its stack.
func recoverWatcher(id int64) {
	if r := recover(); r != nil {
		buf := make([]byte, 4096)
		n := runtime.Stack(buf, false)
		slog.Error("dirmonitor: recovered from panic",
			"id", id,
			"panic", r,
			"stack", string(buf[:n]),
		)
	}
}

// watch runs the monitor's watch strategy: polling, or kernel file events.
func (s *Service) watch(ctx context.Context, dw db.Dirmonitor) error {
	if dw.UsePolling == 1 {
		slog.Debug("dirmonitor: using polling strategy", "id", dw.ID, "dir", dw.Directory)
		return s.runWithPolling(ctx, dw)
	}
	slog.Debug("dirmonitor: using fsnotify strategy", "id", dw.ID, "dir", dw.Directory)
	return s.runWithFsnotify(ctx, dw)
}

// recordStop marks the monitor stopped and, when it failed, logs why for
// the admin's log.
func (s *Service) recordStop(ctx context.Context, dw db.Dirmonitor, err error) {
	if err == nil {
		s.status.Stopped(dw.ID, "")
		return
	}
	s.status.Stopped(dw.ID, err.Error())
	// ctx may already be cancelled (that is often why the monitor
	// stopped), and the log line must still be written.
	_ = s.queries.CreateLog(context.WithoutCancel(ctx), db.CreateLogParams{
		DateTime: time.Now().Unix(),
		Level:    "error",
		Message:  fmt.Sprintf("Folder monitor %s stopped: %s", dw.Directory, err.Error()),
	})
}

// Package dirmonitor uses fsnotify to watch directories for new audio files.
package dirmonitor

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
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

// runDirMonitor dispatches to the appropriate watch strategy for a single entry.
// It includes panic recovery so that a bad file or parser bug cannot kill the
// goroutine permanently.
func (s *Service) runDirMonitor(ctx context.Context, dw db.Dirmonitor) {
	defer func() {
		if r := recover(); r != nil {
			buf := make([]byte, 4096)
			n := runtime.Stack(buf, false)
			slog.Error("dirmonitor: recovered from panic",
				"id", dw.ID,
				"panic", r,
				"stack", string(buf[:n]),
			)
		}
	}()

	slog.Info("dirmonitor: starting watcher",
		"id", dw.ID,
		"dir", dw.Directory,
		"type", dw.Type,
		"polling", dw.UsePolling == 1,
	)

	var err error
	if dw.UsePolling == 1 {
		slog.Debug("dirmonitor: using polling strategy", "id", dw.ID, "dir", dw.Directory)
		err = s.runWithPolling(ctx, dw)
	} else {
		slog.Debug("dirmonitor: using fsnotify strategy", "id", dw.ID, "dir", dw.Directory)
		err = s.runWithFsnotify(ctx, dw)
	}

	if err != nil {
		s.status.Stopped(dw.ID, err.Error())
		// ctx may already be cancelled (that is often why the monitor
		// stopped), and the log line must still be written.
		_ = s.queries.CreateLog(context.WithoutCancel(ctx), db.CreateLogParams{
			DateTime: time.Now().Unix(),
			Level:    "error",
			Message:  fmt.Sprintf("Folder monitor %s stopped: %s", dw.Directory, err.Error()),
		})
	} else {
		s.status.Stopped(dw.ID, "")
	}
	slog.Info("dirmonitor: watcher stopped", "id", dw.ID)
}

// minDebounceMs is the floor for fsnotify debounce to ensure complete file writes.
const minDebounceMs = 2000

// runWithFsnotify watches using kernel inotify/kqueue Create/Write events.
// A per-file debounce timer ensures we only process a file once its writer
// has finished — each new Create or Write resets the timer.
func (s *Service) runWithFsnotify(ctx context.Context, dw db.Dirmonitor) error {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		slog.Error("dirmonitor: failed to create fsnotify watcher", "id", dw.ID, "error", err)
		return fmt.Errorf("cannot watch for file changes on this system: %w", err)
	}
	defer watcher.Close()

	if err := watcher.Add(dw.Directory); err != nil {
		slog.Error("dirmonitor: failed to add directory to watcher",
			"id", dw.ID, "dir", dw.Directory, "error", err)
		return fmt.Errorf("cannot watch the folder: %w", err)
	}
	s.status.Running(dw.ID, status.Watching)

	delayMs := int64(minDebounceMs)
	if dw.Delay.Valid && dw.Delay.Int64 > delayMs {
		delayMs = dw.Delay.Int64
	}
	debounce := time.Duration(delayMs) * time.Millisecond

	timers := make(map[string]*time.Timer)
	var timersMu sync.Mutex

	// stopAllTimers cancels every pending debounce timer.
	stopAllTimers := func() {
		timersMu.Lock()
		defer timersMu.Unlock()
		for path, t := range timers {
			t.Stop()
			delete(timers, path)
		}
	}
	defer stopAllTimers()

	for {
		select {
		case <-ctx.Done():
			return nil
		case event, ok := <-watcher.Events:
			if !ok {
				return fmt.Errorf("the file watcher closed unexpectedly")
			}
			if !event.Has(fsnotify.Create) && !event.Has(fsnotify.Write) {
				continue
			}
			path := event.Name

			timersMu.Lock()
			if t, exists := timers[path]; exists {
				t.Stop()
			}
			timers[path] = time.AfterFunc(debounce, func() {
				timersMu.Lock()
				delete(timers, path)
				timersMu.Unlock()
				s.handleFile(ctx, dw, path)
			})
			timersMu.Unlock()

		case err, ok := <-watcher.Errors:
			if !ok {
				return fmt.Errorf("the file watcher closed unexpectedly")
			}
			slog.Warn("dirmonitor: fsnotify error", "id", dw.ID, "error", err)
			s.status.Trouble(dw.ID, err.Error())
		}
	}
}

// minPollIntervalMs is the floor for the polling delay to prevent tight CPU loops.
const minPollIntervalMs = 500

// runWithPolling scans the directory on a regular ticker.
func (s *Service) runWithPolling(ctx context.Context, dw db.Dirmonitor) error {
	delayMs := int64(2000)
	if dw.Delay.Valid && dw.Delay.Int64 > 0 {
		delayMs = dw.Delay.Int64
	}
	// SECURITY: enforce a minimum polling interval to prevent tight CPU loops.
	if delayMs < minPollIntervalMs {
		slog.Warn("dirmonitor: poll delay below minimum, clamping",
			"id", dw.ID, "requested_ms", delayMs, "min_ms", minPollIntervalMs)
		delayMs = minPollIntervalMs
	}

	ticker := time.NewTicker(time.Duration(delayMs) * time.Millisecond)
	defer ticker.Stop()

	seen := make(map[string]bool)
	s.status.Running(dw.ID, status.Polling)
	trouble := false

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			entries, err := os.ReadDir(dw.Directory)
			if err != nil {
				slog.Warn("dirmonitor: failed to read directory",
					"id", dw.ID, "dir", dw.Directory, "error", err)
				if !trouble {
					trouble = true
					s.status.Trouble(dw.ID, "cannot read the folder: "+err.Error())
				}
				continue
			}
			if trouble {
				trouble = false
				s.status.Trouble(dw.ID, "")
			}
			for _, entry := range entries {
				if entry.IsDir() {
					continue
				}
				path := filepath.Join(dw.Directory, entry.Name())
				if seen[path] {
					continue
				}
				seen[path] = true
				s.handleFile(ctx, dw, path)
			}
			// Prune stale entries from the seen map to prevent unbounded memory
			// growth in long-running deployments (e.g. delete_after=1 leaves
			// entries for already-deleted files).
			current := make(map[string]bool, len(entries))
			for _, entry := range entries {
				if !entry.IsDir() {
					current[filepath.Join(dw.Directory, entry.Name())] = true
				}
			}
			for path := range seen {
				if !current[path] {
					delete(seen, path)
				}
			}
		}
	}
}

// handleFile applies security checks, the extension filter, and calls the
// appropriate parser before handing off to ingestCall.
func (s *Service) handleFile(ctx context.Context, dw db.Dirmonitor, filePath string) {
	// Security: resolve symlinks then reject paths that escape the watched directory.
	watchedReal, err := filepath.EvalSymlinks(filepath.Clean(dw.Directory))
	if err != nil {
		slog.Warn("dirmonitor: failed to resolve watched directory",
			"dir", dw.Directory, "error", err)
		return
	}
	fileReal, err := filepath.EvalSymlinks(filepath.Clean(filePath))
	if err != nil {
		slog.Warn("dirmonitor: failed to resolve file path, rejected",
			"file", filePath, "error", err)
		return
	}
	rel, err := filepath.Rel(watchedReal, fileReal)
	if err != nil || strings.HasPrefix(rel, "..") {
		slog.Warn("dirmonitor: file outside watched directory, rejected",
			"file", filePath, "dir", watchedReal)
		return
	}

	// Extension filter: only process files that match dw.Extension when set.
	if dw.Extension.Valid && dw.Extension.String != "" {
		want := strings.ToLower(dw.Extension.String)
		if !strings.HasPrefix(want, ".") {
			want = "." + want
		}
		got := strings.ToLower(filepath.Ext(filePath))
		if got != want {
			return
		}
	}

	parse := parserForType(dw.Type)
	slog.Debug("dirmonitor: processing file", "id", dw.ID, "file", filePath, "parser", dw.Type)
	parsed, err := parse(dw, fileReal)
	if err != nil {
		slog.Error("dirmonitor: parse error", "id", dw.ID, "file", filePath, "error", err)
		s.status.Seen(dw.ID, filePath, "could not be read: "+err.Error(), 0)
		return
	}
	if parsed == nil {
		// Parser signalled skip (e.g. audio not yet arrived for trunk-recorder sidecar).
		return
	}

	// Apply mask-based metadata extraction from filename. This fills in
	// zero-valued fields (e.g. TalkgroupID, SystemID) that the parser did
	// not extract but the mask can provide. Fields already set by the parser
	// or config overrides are never overwritten.
	maskNote := ""
	if dw.Mask.Valid && dw.Mask.String != "" {
		base := strings.TrimSuffix(filepath.Base(fileReal), filepath.Ext(fileReal))
		if values, ok := ParseMask(dw.Mask.String, base); ok {
			ApplyMaskValues(parsed, values)
			maskNote = ", mask matched"
		} else {
			slog.Debug("dirmonitor: mask did not match filename",
				"id", dw.ID, "mask", dw.Mask.String, "filename", base)
			maskNote = ", mask did not match"
		}
	}

	// Security: the parser may have picked companion files (the audio next to
	// a sidecar, or the sidecar next to audio) that were not the triggering
	// path. Each must resolve inside the watched directory too, or a symlink
	// dropped next to a sidecar could publish any readable file as a call.
	for _, p := range []string{parsed.AudioFilePath, parsed.SidecarPath} {
		if p == "" {
			continue
		}
		f, err := openWithinDir(dw.Directory, p)
		if err != nil {
			slog.Warn("dirmonitor: companion file outside watched directory, rejected",
				"id", dw.ID, "file", p, "error", err)
			s.status.Seen(dw.ID, filePath, "rejected: a companion file lies outside the folder", 0)
			return
		}
		_ = f.Close()
	}

	// File size validation: reject files smaller than a valid audio header
	// (44 bytes is the minimum WAV header size).
	const minAudioBytes = 44
	if fi, err := os.Stat(parsed.AudioFilePath); err != nil {
		slog.Warn("dirmonitor: cannot stat audio file", "id", dw.ID, "file", parsed.AudioFilePath, "error", err)
		s.status.Seen(dw.ID, filePath, "skipped: the audio file could not be read", 0)
		return
	} else if fi.Size() < minAudioBytes {
		slog.Info("dirmonitor: file too small, skipping",
			"id", dw.ID, "file", parsed.AudioFilePath, "size", fi.Size(), "min", minAudioBytes)
		s.status.Seen(dw.ID, filePath, "skipped: the audio file is too small to be a call", 0)
		return
	}

	// DateTime validation: reject calls with zero/missing timestamps.
	if parsed.DateTime.IsZero() {
		slog.Info("dirmonitor: missing or zero datetime, skipping",
			"id", dw.ID, "file", parsed.AudioFilePath)
		s.status.Seen(dw.ID, filePath, "skipped: no date and time could be found"+maskNote, 0)
		return
	}

	callID, err := s.ingestCall(ctx, dw, parsed)
	if err != nil {
		slog.Error("dirmonitor: ingest failed", "id", dw.ID, "file", filePath, "error", err)
		s.status.Seen(dw.ID, filePath, "failed: "+err.Error()+maskNote, 0)
		return
	}
	if callID == 0 {
		s.status.Seen(dw.ID, filePath, "skipped: duplicate or not accepted"+maskNote, 0)
		return
	}
	s.status.Seen(dw.ID, filePath, fmt.Sprintf("became call %d on system %d, talkgroup %d%s",
		callID, parsed.SystemID, parsed.TalkgroupID, maskNote), callID)
}

// openWithinDir opens path for reading only if it is a regular file that
// resolves inside dir. Symlinks are resolved first and the resolved path is
// opened through os.Root, so a file swapped for an escaping symlink after
// the check is still refused.
func openWithinDir(dir, path string) (*os.File, error) {
	base, err := filepath.EvalSymlinks(filepath.Clean(dir))
	if err != nil {
		return nil, err
	}
	resolved, err := filepath.EvalSymlinks(filepath.Clean(path))
	if err != nil {
		return nil, err
	}
	rel, err := filepath.Rel(base, resolved)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return nil, fmt.Errorf("%s resolves outside %s", path, dir)
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	f, err := root.Open(rel)
	if err != nil {
		return nil, err
	}
	if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() {
		_ = f.Close()
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	return f, nil
}

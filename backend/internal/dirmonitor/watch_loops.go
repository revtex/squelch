// Package dirmonitor — the two ways a monitor watches its folder: kernel
// file events with a per-file debounce, or scanning on a timer.
package dirmonitor

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/revtex/squelch/internal/db"
	"github.com/revtex/squelch/internal/dirmonitor/status"
)

// minDebounceMs is the floor for fsnotify debounce to ensure complete file writes.
const minDebounceMs = 2000

// minPollIntervalMs is the floor for the polling delay to prevent tight CPU loops.
const minPollIntervalMs = 500

var errWatcherClosed = errors.New("the file watcher closed unexpectedly")

// runWithFsnotify watches using kernel inotify/kqueue Create/Write events.
// A per-file debounce timer ensures we only process a file once its writer
// has finished — each new Create or Write resets the timer.
func (s *Service) runWithFsnotify(ctx context.Context, dw db.Dirmonitor) error {
	watcher, err := openWatcher(dw)
	if err != nil {
		return err
	}
	defer watcher.Close()
	s.status.Running(dw.ID, status.Watching)
	d := newDebouncer(fsnotifyDebounce(dw), func(path string) { s.handleFile(ctx, dw, path) })
	defer d.stopAll()
	for {
		select {
		case <-ctx.Done():
			return nil
		case event, ok := <-watcher.Events:
			if !ok {
				return errWatcherClosed
			}
			if event.Has(fsnotify.Create) || event.Has(fsnotify.Write) {
				d.touch(event.Name)
			}
		case err, ok := <-watcher.Errors:
			if !ok {
				return errWatcherClosed
			}
			slog.Warn("dirmonitor: fsnotify error", "id", dw.ID, "error", err)
			s.status.Trouble(dw.ID, err.Error())
		}
	}
}

// openWatcher starts kernel file events for the monitor's folder.
func openWatcher(dw db.Dirmonitor) (*fsnotify.Watcher, error) {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		slog.Error("dirmonitor: failed to create fsnotify watcher", "id", dw.ID, "error", err)
		return nil, fmt.Errorf("cannot watch for file changes on this system: %w", err)
	}
	if err := watcher.Add(dw.Directory); err != nil {
		_ = watcher.Close()
		slog.Error("dirmonitor: failed to add directory to watcher",
			"id", dw.ID, "dir", dw.Directory, "error", err)
		return nil, fmt.Errorf("cannot watch the folder: %w", err)
	}
	return watcher, nil
}

// fsnotifyDebounce is the monitor's delay, but never under minDebounceMs.
func fsnotifyDebounce(dw db.Dirmonitor) time.Duration {
	delayMs := int64(minDebounceMs)
	if dw.Delay.Valid && dw.Delay.Int64 > delayMs {
		delayMs = dw.Delay.Int64
	}
	return time.Duration(delayMs) * time.Millisecond
}

// debouncer runs fire for a path once it has been quiet for wait.
type debouncer struct {
	mu     sync.Mutex
	timers map[string]*time.Timer
	wait   time.Duration
	fire   func(path string)
}

func newDebouncer(wait time.Duration, fire func(path string)) *debouncer {
	return &debouncer{timers: make(map[string]*time.Timer), wait: wait, fire: fire}
}

// touch starts, or restarts, the path's wait.
func (d *debouncer) touch(path string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if t, exists := d.timers[path]; exists {
		t.Stop()
	}
	d.timers[path] = time.AfterFunc(d.wait, func() {
		d.mu.Lock()
		delete(d.timers, path)
		d.mu.Unlock()
		d.fire(path)
	})
}

// stopAll cancels every pending wait.
func (d *debouncer) stopAll() {
	d.mu.Lock()
	defer d.mu.Unlock()
	for path, t := range d.timers {
		t.Stop()
		delete(d.timers, path)
	}
}

// runWithPolling scans the directory on a regular ticker.
func (s *Service) runWithPolling(ctx context.Context, dw db.Dirmonitor) error {
	ticker := time.NewTicker(pollDelay(dw))
	defer ticker.Stop()
	p := &poller{s: s, dw: dw, seen: make(map[string]bool)}
	s.status.Running(dw.ID, status.Polling)
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			p.scan(ctx)
		}
	}
}

// pollDelay is the monitor's delay, 2 s when unset, never under minPollIntervalMs.
func pollDelay(dw db.Dirmonitor) time.Duration {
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
	return time.Duration(delayMs) * time.Millisecond
}

// poller is one polling monitor's memory between scans.
type poller struct {
	s       *Service
	dw      db.Dirmonitor
	seen    map[string]bool // files already handled and still in the folder
	trouble bool            // the last scan could not read the folder
}

// scan handles each file not seen before, then forgets files that are gone,
// so the map can't grow without bound (delete_after leaves none behind) and
// a file that comes back is handled again.
func (p *poller) scan(ctx context.Context) {
	entries, err := os.ReadDir(p.dw.Directory)
	if err != nil {
		p.reportTrouble(err)
		return
	}
	p.clearTrouble()
	current := make(map[string]bool, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		path := filepath.Join(p.dw.Directory, entry.Name())
		current[path] = true
		if !p.seen[path] {
			p.seen[path] = true
			p.s.handleFile(ctx, p.dw, path)
		}
	}
	for path := range p.seen {
		if !current[path] {
			delete(p.seen, path)
		}
	}
}

// reportTrouble shows an unreadable folder once, while polling goes on.
func (p *poller) reportTrouble(err error) {
	slog.Warn("dirmonitor: failed to read directory",
		"id", p.dw.ID, "dir", p.dw.Directory, "error", err)
	if !p.trouble {
		p.trouble = true
		p.s.status.Trouble(p.dw.ID, "cannot read the folder: "+err.Error())
	}
}

func (p *poller) clearTrouble() {
	if p.trouble {
		p.trouble = false
		p.s.status.Trouble(p.dw.ID, "")
	}
}

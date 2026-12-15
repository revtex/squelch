// Package dirmonitor — claiming a recording, so it is handled once although
// the watcher reports each of its files.
package dirmonitor

import (
	"path/filepath"
	"sync"
	"time"
)

// pairMemory is how long a recording that came with a sidecar stays claimed after it was
// handled: long enough for the report of its other file, which can come seconds later.
const pairMemory = time.Minute

// claimKey is one file of one monitor. A monitor watches one folder without its subfolders,
// so the file's name is enough.
type claimKey struct {
	monitor int64
	name    string
}

// claims are the recordings being handled, and the recent ones that came with a sidecar. The
// watcher reports each file of a recording (Trunk Recorder's audio and its sidecar) and
// handles each report on its own goroutine; without a claim one call could be stored twice,
// or race itself creating its System and Talkgroup.
type claims struct {
	mu    sync.Mutex
	until map[claimKey]time.Time // the zero time while the recording is being handled
}

// taken reports whether the file belongs to a recording being handled or just handled.
func (c *claims) taken(monitor int64, path string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.forgetExpired()
	_, ok := c.until[claimKey{monitor, filepath.Base(path)}]
	return ok
}

// claim takes every file of one recording, or none and false when one is taken already.
func (c *claims) claim(monitor int64, paths []string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.forgetExpired()
	for _, p := range paths {
		if _, ok := c.until[claimKey{monitor, filepath.Base(p)}]; ok {
			return false
		}
	}
	if c.until == nil {
		c.until = make(map[claimKey]time.Time)
	}
	for _, p := range paths {
		c.until[claimKey{monitor, filepath.Base(p)}] = time.Time{}
	}
	return true
}

// release ends the recording's handling. A recording with a sidecar stays claimed for
// pairMemory; any other is free at once, so a file written again under the same name is
// handled again.
func (c *claims) release(monitor int64, paths []string, paired bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, p := range paths {
		k := claimKey{monitor, filepath.Base(p)}
		if paired {
			c.until[k] = time.Now().Add(pairMemory)
		} else {
			delete(c.until, k)
		}
	}
}

// forgetExpired drops the handled recordings whose memory has run out. The caller holds mu.
func (c *claims) forgetExpired() {
	now := time.Now()
	for k, until := range c.until {
		if !until.IsZero() && now.After(until) {
			delete(c.until, k)
		}
	}
}

// Package dirmonitor — what happens to one file a monitor sees: it must lie
// inside the folder, match the extension filter, parse, pass the mask, have
// its companions inside the folder and real audio with a time, and then it
// is ingested. Each outcome is recorded in the monitor's status.
package dirmonitor

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/revtex/squelch/internal/db"
)

// minAudioBytes is the smallest audio file worth reading: a WAV header.
const minAudioBytes = 44

// fileJob is one file being handled by one monitor.
type fileJob struct {
	dw       db.Dirmonitor
	path     string // as the watcher reported it
	parsed   *ParsedCall
	maskNote string // appended to most results: whether the mask matched
}

// handleFile applies security checks, the extension filter, and calls the
// appropriate parser before handing off to ingestCall.
// A file of a recording that is being handled, or was just handled through its other file,
// is left alone.
func (s *Service) handleFile(ctx context.Context, dw db.Dirmonitor, filePath string) {
	if s.claims.taken(dw.ID, filePath) {
		slog.Debug("dirmonitor: recording already handled", "id", dw.ID, "file", filePath)
		return
	}
	job, ok := s.prepare(dw, filePath)
	if !ok || !s.claims.claim(dw.ID, job.files()) {
		return
	}
	defer s.claims.release(dw.ID, job.files(), job.parsed.SidecarPath != "")
	if reason := checkAudio(job); reason != "" {
		s.status.Seen(dw.ID, filePath, reason, 0)
		return
	}
	s.ingestJob(ctx, job)
}

// files are the recording's files: its audio, and its sidecar when it has one.
func (j *fileJob) files() []string {
	if j.parsed.SidecarPath == "" {
		return []string{j.parsed.AudioFilePath}
	}
	return []string{j.parsed.AudioFilePath, j.parsed.SidecarPath}
}

// prepare confines, filters and parses the file, then applies the mask.
// It reports false for a file to leave alone.
func (s *Service) prepare(dw db.Dirmonitor, filePath string) (*fileJob, bool) {
	realPath, ok := resolveInside(dw.Directory, filePath)
	if !ok || !extensionWanted(dw, filePath) {
		return nil, false
	}
	parsed, ok := s.parse(dw, filePath, realPath)
	if !ok {
		return nil, false
	}
	return &fileJob{dw: dw, path: filePath, parsed: parsed, maskNote: applyMask(dw, parsed, realPath)}, true
}

// resolveInside resolves symlinks and returns the real path, refusing a
// file that escapes the watched directory.
func resolveInside(dir, filePath string) (string, bool) {
	watchedReal, err := filepath.EvalSymlinks(filepath.Clean(dir))
	if err != nil {
		slog.Warn("dirmonitor: failed to resolve watched directory", "dir", dir, "error", err)
		return "", false
	}
	fileReal, err := filepath.EvalSymlinks(filepath.Clean(filePath))
	if err != nil {
		slog.Warn("dirmonitor: failed to resolve file path, rejected", "file", filePath, "error", err)
		return "", false
	}
	rel, err := filepath.Rel(watchedReal, fileReal)
	if err != nil || strings.HasPrefix(rel, "..") {
		slog.Warn("dirmonitor: file outside watched directory, rejected", "file", filePath, "dir", watchedReal)
		return "", false
	}
	return fileReal, true
}

// extensionWanted applies the monitor's extension filter, when it has one.
func extensionWanted(dw db.Dirmonitor, filePath string) bool {
	if !dw.Extension.Valid || dw.Extension.String == "" {
		return true
	}
	want := strings.ToLower(dw.Extension.String)
	if !strings.HasPrefix(want, ".") {
		want = "." + want
	}
	return strings.ToLower(filepath.Ext(filePath)) == want
}

// parse runs the monitor type's parser. It reports false for a file that
// failed (recorded in the status) or that the parser skipped, such as a
// trunk-recorder sidecar whose audio has not arrived.
func (s *Service) parse(dw db.Dirmonitor, filePath, realPath string) (*ParsedCall, bool) {
	slog.Debug("dirmonitor: processing file", "id", dw.ID, "file", filePath, "parser", dw.Type)
	parsed, err := parserForType(dw.Type)(dw, realPath)
	if err != nil {
		slog.Error("dirmonitor: parse error", "id", dw.ID, "file", filePath, "error", err)
		s.status.Seen(dw.ID, filePath, "could not be read: "+err.Error(), 0)
		return nil, false
	}
	return parsed, parsed != nil
}

// applyMask fills, from the file name, fields the parser left empty (e.g.
// TalkgroupID, SystemID); fields the parser or config set are never
// overwritten. It returns the note for the file's result.
func applyMask(dw db.Dirmonitor, parsed *ParsedCall, realPath string) string {
	if !dw.Mask.Valid || dw.Mask.String == "" {
		return ""
	}
	base := strings.TrimSuffix(filepath.Base(realPath), filepath.Ext(realPath))
	if values, ok := ParseMask(dw.Mask.String, base); ok {
		ApplyMaskValues(parsed, values)
		return ", mask matched"
	}
	slog.Debug("dirmonitor: mask did not match filename", "id", dw.ID, "mask", dw.Mask.String, "filename", base)
	return ", mask did not match"
}

// checkAudio returns why the parsed call can't be ingested, or "".
func checkAudio(j *fileJob) string {
	if reason := companionsOutside(j); reason != "" {
		return reason
	}
	if reason := audioSizeProblem(j); reason != "" {
		return reason
	}
	if j.parsed.DateTime.IsZero() {
		slog.Info("dirmonitor: missing or zero datetime, skipping", "id", j.dw.ID, "file", j.parsed.AudioFilePath)
		return "skipped: no date and time could be found" + j.maskNote
	}
	return ""
}

// companionsOutside refuses the call when a companion file the parser picked
// (the audio next to a sidecar, or the sidecar next to audio) resolves
// outside the folder: else a symlink dropped next to a sidecar could
// publish any readable file as a call.
func companionsOutside(j *fileJob) string {
	for _, p := range []string{j.parsed.AudioFilePath, j.parsed.SidecarPath} {
		if p == "" {
			continue
		}
		f, err := openWithinDir(j.dw.Directory, p)
		if err != nil {
			slog.Warn("dirmonitor: companion file outside watched directory, rejected", "id", j.dw.ID, "file", p, "error", err)
			return "rejected: a companion file lies outside the folder"
		}
		_ = f.Close()
	}
	return ""
}

// audioSizeProblem refuses audio that can't be read or is smaller than a
// WAV header.
func audioSizeProblem(j *fileJob) string {
	fi, err := os.Stat(j.parsed.AudioFilePath)
	if err != nil {
		slog.Warn("dirmonitor: cannot stat audio file", "id", j.dw.ID, "file", j.parsed.AudioFilePath, "error", err)
		return "skipped: the audio file could not be read"
	}
	if fi.Size() < minAudioBytes {
		slog.Info("dirmonitor: file too small, skipping",
			"id", j.dw.ID, "file", j.parsed.AudioFilePath, "size", fi.Size(), "min", minAudioBytes)
		return "skipped: the audio file is too small to be a call"
	}
	return ""
}

// ingestJob turns the file into a Call and records what came of it.
func (s *Service) ingestJob(ctx context.Context, j *fileJob) {
	callID, err := s.ingestCall(ctx, j.dw, j.parsed)
	switch {
	case err != nil:
		slog.Error("dirmonitor: ingest failed", "id", j.dw.ID, "file", j.path, "error", err)
		s.seen(j, "failed: "+err.Error(), 0)
	case callID == 0:
		s.seen(j, "skipped: duplicate or not accepted", 0)
	default:
		s.seen(j, fmt.Sprintf("became call %d on system %d, talkgroup %d",
			callID, j.parsed.SystemID, j.parsed.TalkgroupID), callID)
	}
}

func (s *Service) seen(j *fileJob, result string, callID int64) {
	s.status.Seen(j.dw.ID, j.path, result+j.maskNote, callID)
}

// openWithinDir opens path for reading only if it is a regular file that
// resolves inside dir. Symlinks are resolved first and the resolved path is
// opened through os.Root, so a file swapped for an escaping symlink after
// the check is still refused.
func openWithinDir(dir, path string) (*os.File, error) {
	base, rel, err := relInside(dir, path)
	if err != nil {
		return nil, err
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

// relInside resolves dir and path through symlinks and returns the real
// dir and path's place under it, or an error when path lies outside.
func relInside(dir, path string) (base, rel string, err error) {
	base, err = filepath.EvalSymlinks(filepath.Clean(dir))
	if err != nil {
		return "", "", err
	}
	resolved, err := filepath.EvalSymlinks(filepath.Clean(path))
	if err != nil {
		return "", "", err
	}
	rel, err = filepath.Rel(base, resolved)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", "", fmt.Errorf("%s resolves outside %s", path, dir)
	}
	return base, rel, nil
}

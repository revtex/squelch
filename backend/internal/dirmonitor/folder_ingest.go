package dirmonitor

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/revtex/squelch/internal/audio"
	"github.com/revtex/squelch/internal/db"
	"github.com/revtex/squelch/internal/ingest"
)

// ingestCall turns a parsed recording into a Call through the shared ingest service, then
// deletes the recording and its sidecar when the monitor says to. It returns the new Call's
// ID, or 0 when ingest skipped the Call (a blacklisted Talkgroup, a duplicate).
func (s *Service) ingestCall(ctx context.Context, dw db.Dirmonitor, parsed *ParsedCall) (int64, error) {
	slog.Debug("dirmonitor: ingest pipeline start", "id", dw.ID, "system_id", parsed.SystemID,
		"system_label", parsed.SystemLabel, "talkgroup_id", parsed.TalkgroupID, "file", parsed.AudioFilePath)
	dest, err := s.destination(ctx, dw)
	if err != nil {
		return 0, err
	}
	dest.apply(parsed)
	if err := s.resolveIDs(ctx, parsed); err != nil {
		return 0, err
	}
	res, err := s.ingest.Ingest(ctx, folderCall(dw, parsed))
	if err == nil {
		err = outcomeError(res.Outcome, parsed)
	}
	if err != nil || res.Outcome != ingest.Accepted {
		return 0, err
	}
	if dw.DeleteAfter == 1 {
		deleteSources(dw, parsed)
	}
	return res.CallID, nil
}

// destination is a monitor's fixed System and Talkgroup as radio numbers; 0 where it has
// none. The monitor stores their row IDs, and a Call needs their radio numbers.
type destination struct {
	system, talkgroup int64
}

// destination looks up the monitor's fixed System and Talkgroup. A Talkgroup link also
// names its System when the monitor has none. Trunk Recorder's sidecar always names its
// own, so a Trunk Recorder monitor has no fixed destination (the admin form offers none).
func (s *Service) destination(ctx context.Context, dw db.Dirmonitor) (destination, error) {
	if strings.EqualFold(dw.Type, "trunk-recorder") {
		return destination{}, nil
	}
	d, systemRow, err := s.linkedTalkgroup(ctx, dw)
	if err != nil || systemRow == 0 {
		return d, err
	}
	system, err := s.queries.GetSystem(ctx, systemRow)
	if err != nil {
		return d, fmt.Errorf("look up the monitor's system (row %d): %w", systemRow, err)
	}
	d.system = system.SystemID
	return d, nil
}

// linkedTalkgroup is the monitor's Talkgroup as a radio number, and the row of the System to
// use: the monitor's own link, else the Talkgroup's System.
func (s *Service) linkedTalkgroup(ctx context.Context, dw db.Dirmonitor) (destination, int64, error) {
	systemRow := int64(0)
	if dw.SystemID.Valid {
		systemRow = dw.SystemID.Int64
	}
	if !dw.TalkgroupID.Valid {
		return destination{}, systemRow, nil
	}
	tg, err := s.queries.GetTalkgroup(ctx, dw.TalkgroupID.Int64)
	if err != nil {
		return destination{}, 0, fmt.Errorf("look up the monitor's talkgroup (row %d): %w", dw.TalkgroupID.Int64, err)
	}
	if systemRow == 0 {
		systemRow = tg.SystemID
	}
	return destination{talkgroup: tg.TalkgroupID}, systemRow, nil
}

// apply sends the recording to the destination, whatever the file named.
func (d destination) apply(parsed *ParsedCall) {
	if d.talkgroup != 0 {
		parsed.TalkgroupID = d.talkgroup
	}
	if d.system != 0 {
		parsed.SystemID, parsed.SystemLabel = d.system, ""
	}
}

// resolveIDs checks the recording names a Talkgroup and a System, and turns a System known
// only by its label (SDRTrunk, a Trunk Recorder sidecar without sys_num) into its ID.
func (s *Service) resolveIDs(ctx context.Context, parsed *ParsedCall) error {
	if parsed.SystemID == 0 && strings.TrimSpace(parsed.SystemLabel) == "" {
		return fmt.Errorf("no system ID in parsed call for file %s", parsed.AudioFilePath)
	}
	if parsed.TalkgroupID == 0 {
		return fmt.Errorf("no talkgroup ID in parsed call for file %s", parsed.AudioFilePath)
	}
	if parsed.SystemID == 0 {
		return s.systemByLabel(ctx, parsed)
	}
	return nil
}

// systemCreateAttempts bounds the tries at creating a System from a label: another recording
// can take the same free System ID at the same moment.
const systemCreateAttempts = 3

// errSystemCreate marks a failed insert of a System created from a label.
var errSystemCreate = errors.New("auto-create system")

// systemByLabel sets the System ID of the System labelled parsed.SystemLabel, creating that
// System when autoPopulateSystems is on. One label is resolved at a time: else two recordings
// naming a new System could both miss it and create it twice, under different IDs.
func (s *Service) systemByLabel(ctx context.Context, parsed *ParsedCall) error {
	label := strings.TrimSpace(parsed.SystemLabel)
	s.labelMu.Lock()
	defer s.labelMu.Unlock()
	err := s.findOrCreateSystem(ctx, parsed, label)
	for try := 1; try < systemCreateAttempts && errors.Is(err, errSystemCreate); try++ {
		err = s.findOrCreateSystem(ctx, parsed, label)
	}
	return err
}

// findOrCreateSystem is one try: the System labelled label, else a new one.
func (s *Service) findOrCreateSystem(ctx context.Context, parsed *ParsedCall, label string) error {
	system, err := s.queries.GetSystemByLabel(ctx, label)
	switch {
	case err == nil:
		parsed.SystemID = system.SystemID
		return nil
	case !errors.Is(err, sql.ErrNoRows):
		return fmt.Errorf("query system label %q: %w", label, err)
	case s.setting(ctx, "autoPopulateSystems") != "true":
		return fmt.Errorf("system %q not found and autoPopulateSystems is disabled", label)
	}
	return s.createSystemFromLabel(ctx, parsed, label)
}

// createSystemFromLabel adds a System labelled label, with the next free System ID.
func (s *Service) createSystemFromLabel(ctx context.Context, parsed *ParsedCall, label string) error {
	systems, err := s.queries.ListSystems(ctx)
	if err != nil {
		return fmt.Errorf("list systems for auto-create: %w", err)
	}
	next := int64(1)
	for _, existing := range systems {
		next = max(next, existing.SystemID+1)
	}
	id, err := s.queries.CreateSystem(ctx, db.CreateSystemParams{SystemID: next, Label: label, AutoPopulateTalkgroups: 1})
	if err != nil {
		return fmt.Errorf("%w %q: %w", errSystemCreate, label, err)
	}
	slog.Info("dirmonitor: auto-populated system from label", "system_label", label, "system_id", next, "db_id", id)
	s.hub.BroadcastCFG(ctx)
	parsed.SystemID = next
	return nil
}

// setting reads a setting, "" when it is missing.
func (s *Service) setting(ctx context.Context, key string) string {
	v, err := s.queries.GetSetting(ctx, key)
	if err != nil {
		return ""
	}
	return v.Value
}

// outcomeError is the monitor's error for a Call ingest refused for want of a System or
// Talkgroup; nil for every other outcome.
func outcomeError(out ingest.Outcome, parsed *ParsedCall) error {
	switch out {
	case ingest.SystemNotFound:
		return fmt.Errorf("system %d not found and autoPopulateSystems is disabled", parsed.SystemID)
	case ingest.TalkgroupNotFound:
		return fmt.Errorf("talkgroup %d not found and auto-populate is disabled for this system", parsed.TalkgroupID)
	case ingest.Accepted, ingest.Forbidden, ingest.Blacklisted, ingest.Duplicate:
	}
	return nil
}

// folderCall is the parsed recording as an ingest.Call. A zero number or an empty text means
// the Recorder did not say.
func folderCall(dw db.Dirmonitor, p *ParsedCall) *ingest.Call {
	return &ingest.Call{
		Via: "folder", SystemID: p.SystemID, SystemLabel: strings.TrimSpace(p.SystemLabel), TalkgroupID: p.TalkgroupID,
		Talkgroup: ingest.TalkgroupInfo{Label: p.TalkgroupTitle, Name: p.TalkgroupName,
			Tag: p.TalkgroupTag, Group: p.TalkgroupGroup},
		Time:      p.DateTime,
		Audio:     folderAudio{dir: dw.Directory, path: p.AudioFilePath},
		Frequency: positive(p.Frequency), Duration: positive(p.Duration), Source: positive(p.Source),
		Sources: text(p.SourcesJSON), Frequencies: text(p.FreqsJSON), Patches: text(p.PatchesJSON),
		Site: text(p.Site), Channel: text(p.Channel), Decoder: text(p.Decoder),
	}
}

func positive(n int64) sql.NullInt64 {
	return sql.NullInt64{Int64: n, Valid: n > 0}
}

func text(s string) sql.NullString {
	return sql.NullString{String: s, Valid: s != ""}
}

// folderAudio is a recording in a watched folder.
type folderAudio struct {
	dir, path string
}

// Store copies the recording into the recordings folder. It opens the file through
// openWithinDir, so a file swapped for an escaping symlink is refused.
func (a folderAudio) Store(ctx context.Context, p *audio.Processor, mode audio.ConversionMode,
	preset audio.EncodingPreset) (string, error) {
	f, err := openWithinDir(a.dir, a.path)
	if err != nil {
		return "", fmt.Errorf("open audio: %w", err)
	}
	defer f.Close()
	return p.StoreReader(ctx, f, filepath.Base(a.path), mode, preset)
}

// Type is the MIME type the file's extension names.
func (a folderAudio) Type() string {
	return mimeFromExt(filepath.Ext(a.path))
}

// mimeFromExt maps a file extension (including leading dot) to an audio MIME type.
func mimeFromExt(ext string) string {
	types := map[string]string{".mp3": "audio/mpeg", ".wav": "audio/wav", ".m4a": "audio/mp4",
		".aac": "audio/aac", ".ogg": "audio/ogg", ".flac": "audio/flac", ".opus": "audio/opus"}
	if t, ok := types[strings.ToLower(ext)]; ok {
		return t
	}
	return "application/octet-stream"
}

// deleteSources deletes the recording and its sidecar. The deletes go through an os.Root of
// the watched folder, so neither can reach outside it.
func deleteSources(dw db.Dirmonitor, parsed *ParsedCall) {
	root, err := os.OpenRoot(filepath.Clean(dw.Directory))
	if err != nil {
		slog.Warn("dirmonitor: failed to open watched directory root", "dir", dw.Directory, "error", err)
		return
	}
	defer root.Close()
	watchedReal, _ := filepath.EvalSymlinks(filepath.Clean(dw.Directory))
	removeWithinRoot(root, watchedReal, parsed.AudioFilePath, "source file")
	if parsed.SidecarPath != "" {
		removeWithinRoot(root, watchedReal, parsed.SidecarPath, "sidecar file")
	}
}

// removeWithinRoot deletes absPath when it resolves inside watchedReal, the folder root opens.
func removeWithinRoot(root *os.Root, watchedReal, absPath, label string) {
	realPath, _ := filepath.EvalSymlinks(filepath.Clean(absPath))
	rel, err := filepath.Rel(watchedReal, realPath)
	if err != nil || strings.HasPrefix(rel, "..") || rel == "." {
		slog.Warn("dirmonitor: refusing to delete "+label+" outside watched directory", "file", absPath, "dir", root.Name())
		return
	}
	if err := root.Remove(rel); err != nil && !os.IsNotExist(err) {
		slog.Warn("dirmonitor: failed to delete "+label, "file", rel, "error", err)
	}
}

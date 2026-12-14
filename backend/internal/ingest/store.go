package ingest

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"path/filepath"
	"strconv"

	"github.com/revtex/squelch/internal/audio"
	"github.com/revtex/squelch/internal/db"
)

// checkDuplicate refuses a Call when one on the same Talkgroup lies within the duplicate
// window (duplicateDetectionTimeFrame ms, 2000 by default), unless disableDuplicateDetection
// is set. A failed check lets the Call through.
func (r *run) checkDuplicate(ctx context.Context) (Outcome, error) {
	if r.setting(ctx, "disableDuplicateDetection") == "true" {
		return Accepted, nil
	}
	window := int64(2000)
	if v, err := strconv.ParseInt(r.setting(ctx, "duplicateDetectionTimeFrame"), 10, 64); err == nil {
		window = v
	}
	dup, err := audio.IsDuplicate(ctx, r.deps.Queries, r.system.ID, r.talkgroup.ID, r.call.Time, window)
	if err != nil {
		slog.Error("ingest: duplicate detection failed", "via", r.call.Via, "error", err)
		return Accepted, nil
	}
	if dup {
		r.log("ingest: duplicate call rejected", "system_id", r.system.SystemID, "talkgroup_id", r.call.TalkgroupID)
		return Duplicate, nil
	}
	return Accepted, nil
}

// store saves the recording, converted as the audioConversion and audioEncodingPreset
// settings say, and probes its length when the Recorder sent none.
func (r *run) store(ctx context.Context) error {
	mode := audio.ConversionDisabled
	if m, err := strconv.Atoi(r.setting(ctx, "audioConversion")); err == nil {
		mode = audio.ConversionMode(m)
	}
	preset := audio.ParseEncodingPreset(r.setting(ctx, "audioEncodingPreset"))
	rel, err := r.call.Audio.Store(ctx, r.deps.Processor, mode, preset)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrStoreAudio, err)
	}
	r.relPath = rel
	r.audioType = r.call.Audio.Type()
	if mode != audio.ConversionDisabled {
		r.audioType = audio.OutputMIME(preset)
	}
	if !r.call.Duration.Valid {
		if d := audio.ProbeDurationMs(ctx, r.absPath()); d > 0 {
			r.call.Duration.Int64, r.call.Duration.Valid = d, true
		}
	}
	return nil
}

// absPath is the stored recording's path on disk.
func (r *run) absPath() string {
	return filepath.Join(r.deps.Processor.RecordingsDir(), r.relPath)
}

// insert adds the Call's row.
func (r *run) insert(ctx context.Context) error {
	c := r.call
	id, err := r.deps.Queries.CreateCall(ctx, db.CreateCallParams{
		AudioPath: r.relPath, AudioName: filepath.Base(r.relPath), AudioType: r.audioType,
		DateTime: c.Time.Unix(), Frequency: c.Frequency, Duration: c.Duration, Source: c.Source,
		SourcesJson: c.Sources, FrequenciesJson: c.Frequencies, PatchesJson: c.Patches,
		SystemID: r.system.ID, TalkgroupID: sql.NullInt64{Int64: r.talkgroup.ID, Valid: true},
		Site: c.Site, Channel: c.Channel, Decoder: c.Decoder,
		ErrorCount: c.ErrorCount, SpikeCount: c.SpikeCount, TalkerAlias: c.TalkerAlias, ApiKeyID: c.APIKeyID,
	})
	if err != nil {
		return fmt.Errorf("insert call record: %w", err)
	}
	r.callID = id
	return nil
}

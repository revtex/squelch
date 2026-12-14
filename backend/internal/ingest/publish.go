package ingest

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"path/filepath"

	"github.com/revtex/squelch/internal/audio"
	"github.com/revtex/squelch/internal/db"
	"github.com/revtex/squelch/internal/ws"
)

// publish runs the steps after the Call is stored. None of them can refuse the Call, and none
// waits: an upload's reply goes out only when its handler returns.
func (r *run) publish(ctx context.Context) {
	r.saveUnits(ctx)
	r.broadcast(ctx)
	r.logAccepted()
	r.notify(ctx)
	r.transcribe(ctx)
}

// saveUnits labels the Units the sources list tags, and the Call's Unit with its talker alias.
func (r *run) saveUnits(ctx context.Context) {
	c := r.call
	if c.Sources.Valid {
		upsertUnitsFromSources(ctx, r.deps.Queries, r.system.ID, c.Sources.String)
	}
	if !c.Source.Valid || !c.TalkerAlias.Valid {
		return
	}
	if err := r.deps.Queries.UpsertUnit(ctx, db.UpsertUnitParams{
		SystemID: r.system.ID, UnitID: c.Source.Int64, Label: c.TalkerAlias,
	}); err != nil {
		slog.Warn("ingest: failed to upsert unit from talkerAlias",
			"via", c.Via, "unit_id", c.Source.Int64, "talkerAlias", c.TalkerAlias.String, "error", err)
	}
}

// broadcast sends the Call to the listeners allowed to hear its Talkgroup.
func (r *run) broadcast(ctx context.Context) {
	if r.deps.Hub == nil {
		return
	}
	systemID, talkgroupID := r.system.ID, r.talkgroup.ID
	r.deps.Hub.BroadcastCAL(ctx, r.calPayload(), func(cl *ws.Client) bool {
		return cl.CanReceive(systemID, talkgroupID)
	})
}

// calPayload is the CAL message's call object: the optional fields only when set.
func (r *run) calPayload() map[string]any {
	c := r.call
	p := map[string]any{
		"id": r.callID, "audioName": filepath.Base(r.relPath), "audioType": r.audioType,
		"dateTime": c.Time.Unix(), "systemId": r.system.SystemID, "system": r.system.ID,
		"talkgroupId": r.talkgroup.TalkgroupID, "talkgroup": r.talkgroup.ID,
	}
	for key, v := range map[string]sql.NullInt64{"frequency": c.Frequency, "duration": c.Duration,
		"source": c.Source, "errorCount": c.ErrorCount, "spikeCount": c.SpikeCount} {
		if v.Valid {
			p[key] = v.Int64
		}
	}
	for key, v := range map[string]sql.NullString{"site": c.Site, "channel": c.Channel, "decoder": c.Decoder,
		"talkerAlias": c.TalkerAlias, "sources": c.Sources, "frequencies": c.Frequencies} {
		if v.Valid {
			p[key] = v.String
		}
	}
	return p
}

func (r *run) logAccepted() {
	attrs := []any{"call_id", r.callID, "system_id", r.system.SystemID,
		"talkgroup_id", r.talkgroup.TalkgroupID, "audio_path", r.relPath}
	if r.call.APIKeyID.Valid {
		attrs = append(attrs, "api_key_id", r.call.APIKeyID.Int64)
	}
	if r.call.Duration.Valid {
		attrs = append(attrs, "duration_ms", r.call.Duration.Int64)
	}
	r.log("ingest: call accepted", attrs...)
}

// notify passes the Call to the forwarding services, with its Group and Tag labels.
func (r *run) notify(ctx context.Context) {
	if r.deps.Notifier == nil {
		return
	}
	c, tg := r.call, r.talkgroup
	group, tag := r.labels(ctx)
	r.deps.Notifier.Notify(CallEvent{
		CallID: r.callID, AudioPath: r.relPath, AudioName: filepath.Base(r.relPath), AudioType: r.audioType,
		DateTime: c.Time.Unix(), SystemID: r.system.SystemID, System: r.system.ID,
		TalkgroupID: tg.TalkgroupID, Talkgroup: tg.ID,
		Frequency: c.Frequency.Int64, Duration: c.Duration.Int64, Source: c.Source.Int64,
		Sources: c.Sources.String, Frequencies: c.Frequencies.String, Patches: c.Patches.String,
		SystemLabel: r.system.Label, TalkgroupLabel: tg.Label.String, TalkgroupName: tg.Name.String,
		TalkgroupGroup: group, TalkgroupTag: tag, TalkerAlias: c.TalkerAlias.String,
	})
}

// labels are the Talkgroup's Group and Tag labels, "" when unset or unreadable.
func (r *run) labels(ctx context.Context) (group, tag string) {
	tg := r.talkgroup
	if tg.GroupID.Valid {
		if g, err := r.deps.Queries.GetGroup(ctx, tg.GroupID.Int64); err == nil {
			group = g.Label
		}
	}
	if tg.TagID.Valid {
		if t, err := r.deps.Queries.GetTag(ctx, tg.TagID.Int64); err == nil {
			tag = t.Label
		}
	}
	return group, tag
}

// transcribe queues the Call for transcription without waiting on go-whisper. A full backlog
// is not worth a warning: recovery picks the Call up later.
func (r *run) transcribe(ctx context.Context) {
	if r.deps.Transcriber == nil {
		return
	}
	err := r.deps.Transcriber.Submit(ctx, audio.TranscriptionJob{
		CallID: r.callID, AudioPath: r.absPath(), DurationMs: r.call.Duration.Int64,
	})
	if err != nil && !errors.Is(err, audio.ErrTranscriptionBacklogFull) {
		slog.Warn("ingest: failed to enqueue transcription", "via", r.call.Via, "call_id", r.callID, "error", err)
	}
}

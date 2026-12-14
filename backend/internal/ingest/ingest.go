// Package ingest turns a recording a Recorder sent into a Call. Every way in (the legacy and v1
// upload endpoints and the folder monitors) parses its own input into a Call and then runs the
// same steps here: find or create the System and Talkgroup, apply the blacklist and the duplicate
// check, store the audio, insert the Call and its Units, and tell the listeners, the forwarding
// services and transcription about it.
package ingest

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"github.com/revtex/squelch/internal/audio"
	"github.com/revtex/squelch/internal/db"
	"github.com/revtex/squelch/internal/downstream"
	"github.com/revtex/squelch/internal/ws"
)

// CallEvent is what the forwarding services receive for each accepted Call.
type CallEvent = downstream.CallEvent

// Notifier passes accepted Calls on to the Downstream and Webhook services.
type Notifier interface {
	Notify(event CallEvent)
}

// Deps are the services ingest uses. Hub, Notifier and Transcriber may be nil.
type Deps struct {
	Queries     *db.Queries
	Processor   *audio.Processor
	Hub         *ws.Hub
	Notifier    Notifier
	Transcriber audio.Transcriber
}

// Service runs the ingest steps.
type Service struct {
	deps Deps
}

// New returns a Service using deps.
func New(deps Deps) *Service {
	return &Service{deps: deps}
}

// Audio is a Call's recording, wherever it came from.
type Audio interface {
	// Store saves the recording under the recordings folder, converted by mode and preset,
	// and returns its path relative to that folder.
	Store(ctx context.Context, p *audio.Processor, mode audio.ConversionMode, preset audio.EncodingPreset) (string, error)
	// Type is the recording's MIME type when it is stored unconverted.
	Type() string
}

// TalkgroupInfo is what a Recorder says about a Talkgroup. It names a new Talkgroup and
// fills the empty fields of an existing one; it never replaces a value already set.
type TalkgroupInfo struct {
	Label, Name, Tag, Group string
}

// Call is one recording with the metadata its Recorder sent.
type Call struct {
	Via         string // how it arrived, for the log: "legacy", "v1" or "folder"
	SystemID    int64  // the radio System ID
	SystemLabel string // the label for a System created for it
	TalkgroupID int64  // the radio Talkgroup ID
	Talkgroup   TalkgroupInfo
	Time        time.Time
	Audio       Audio

	Frequency, Duration, Source, ErrorCount, SpikeCount sql.NullInt64
	Sources, Frequencies, Patches                       sql.NullString // JSON arrays
	Site, Channel, Decoder, TalkerAlias                 sql.NullString
	APIKeyID                                            sql.NullInt64

	// MayUseSystem says whether the Call may go to a System; nil allows every System.
	// exists is false for a System not created yet.
	MayUseSystem func(exists bool, systemDBID int64) bool
}

// Outcome is what became of a Call.
type Outcome int

// The outcomes. Every one but Accepted leaves nothing stored.
const (
	Accepted          Outcome = iota
	Forbidden                 // MayUseSystem refused the System
	SystemNotFound            // no such System, and Systems are not auto-created
	TalkgroupNotFound         // no such Talkgroup, and the System does not auto-create them
	Blacklisted               // the System blacklists the Talkgroup
	Duplicate                 // a Call on the same Talkgroup at the same time exists
)

// Result is the Outcome and, when Accepted, the new Call's ID.
type Result struct {
	Outcome Outcome
	CallID  int64
}

// ErrStoreAudio marks an error storing the recording, as opposed to a database error.
var ErrStoreAudio = errors.New("store audio")

// Ingest runs every step for c. An error means a step failed and nothing more ran; the
// Outcome of an error is Accepted only in name.
func (s *Service) Ingest(ctx context.Context, c *Call) (Result, error) {
	c.fillFromLists()
	r := &run{Service: s, call: c}
	for _, step := range []func(context.Context) (Outcome, error){r.resolveSystem, r.checkBlacklist, r.resolveTalkgroup, r.checkDuplicate} {
		if out, err := step(ctx); out != Accepted || err != nil {
			return Result{Outcome: out}, err
		}
	}
	if err := r.store(ctx); err != nil {
		return Result{}, err
	}
	if err := r.insert(ctx); err != nil {
		return Result{}, err
	}
	r.publish(ctx)
	return Result{Outcome: Accepted, CallID: r.callID}, nil
}

// run is one Call going through the steps.
type run struct {
	*Service
	call      *Call
	system    db.System
	talkgroup db.Talkgroup
	relPath   string
	audioType string
	callID    int64
}

// setting reads a setting, "" when it is missing.
func (r *run) setting(ctx context.Context, key string) string {
	v, err := r.deps.Queries.GetSetting(ctx, key)
	if err != nil {
		return ""
	}
	return v.Value
}

// log is slog.Info with the Call's way in.
func (r *run) log(msg string, args ...any) {
	slog.Info(msg, append([]any{"via", r.call.Via}, args...)...)
}

func (r *run) checkBlacklist(_ context.Context) (Outcome, error) {
	if isBlacklisted(r.system.BlacklistsJson, r.call.TalkgroupID) {
		r.log("ingest: talkgroup is blacklisted", "system_id", r.system.SystemID, "talkgroup_id", r.call.TalkgroupID)
		return Blacklisted, nil
	}
	return Accepted, nil
}

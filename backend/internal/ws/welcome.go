// Package ws — the welcome and config frames: what a Listener receives on
// connecting, and the config the hub re-sends when it changes, scoped to
// each client's grants.
package ws

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"

	"github.com/coder/websocket"
	"github.com/revtex/squelch/internal/auth"
	"github.com/revtex/squelch/internal/db"
)

// sendWelcome sends the post-auth welcome frames (legacy VER+CFG, native
// connection.welcome + scanner.config). The client's grants scope the
// systems and talkgroups in the config; nil sends all.
func (c *Client) sendWelcome(ctx context.Context) error {
	slog.Debug("ws: sending welcome", "v1", c.isV1())
	branding := c.setting(ctx, "branding")
	email := c.setting(ctx, "email")
	var welcome []byte
	var err error
	if c.isV1() {
		welcome, err = NewWelcomeV1(c.hub.version, branding, email)
	} else {
		welcome, err = NewVERMessage(c.hub.version, branding, email)
	}
	if err != nil {
		return err
	}
	if err := c.conn.Write(ctx, websocket.MessageText, welcome); err != nil {
		return err
	}
	legacyCFG, v1CFG, err := buildCFGFrames(ctx, c.queries, c.grants)
	if err != nil {
		return err
	}
	if c.isV1() {
		return c.conn.Write(ctx, websocket.MessageText, v1CFG)
	}
	return c.conn.Write(ctx, websocket.MessageText, legacyCFG)
}

// setting reads a setting, or "" when it is not set.
func (c *Client) setting(ctx context.Context, key string) string {
	if s, err := c.queries.GetSetting(ctx, key); err == nil {
		return s.Value
	}
	return ""
}

// systemInGrants reports whether any grant covers systemID. Nil grants cover
// every system.
func systemInGrants(grants []systemGrant, systemID int64) bool {
	if grants == nil {
		return true
	}
	for _, g := range grants {
		if g.ID == systemID {
			return true
		}
	}
	return false
}

// buildCFGFrames returns the legacy and native (v1) CFG frames for the
// current database state. Both frames carry the same config payload, only
// the wire envelope differs.
func buildCFGFrames(ctx context.Context, queries *db.Queries, grants []systemGrant) (legacy, v1 []byte, err error) {
	payload, err := buildCFGPayload(ctx, queries, grants)
	if err != nil {
		return nil, nil, err
	}
	legacy, err = NewCFGMessage(payload)
	if err != nil {
		return nil, nil, err
	}
	v1, err = NewScannerConfigV1(payload)
	if err != nil {
		return nil, nil, err
	}
	return legacy, v1, nil
}

// tgCfg is one talkgroup in the config, with its group and tag as labels,
// matching the TalkgroupConfig type the frontend expects.
type tgCfg struct {
	ID          int64  `json:"id"`
	TalkgroupID int64  `json:"talkgroupId"`
	Label       string `json:"label,omitempty"`
	Name        string `json:"name,omitempty"`
	Group       string `json:"group,omitempty"`
	Tag         string `json:"tag,omitempty"`
	LedColor    string `json:"ledColor,omitempty"`
	Frequency   *int64 `json:"frequency,omitempty"`
}

type sysCfg struct {
	ID         int64   `json:"id"`
	SystemID   int64   `json:"systemId"`
	Label      string  `json:"label"`
	LedColor   string  `json:"ledColor,omitempty"`
	Talkgroups []tgCfg `json:"talkgroups"`
}

// cfgLabels maps group and tag ids to their labels.
type cfgLabels struct {
	groups map[int64]string
	tags   map[int64]string
}

func loadCFGLabels(ctx context.Context, queries *db.Queries) cfgLabels {
	groups, _ := queries.ListGroups(ctx)
	tags, _ := queries.ListTags(ctx)
	l := cfgLabels{groups: make(map[int64]string, len(groups)), tags: make(map[int64]string, len(tags))}
	for _, g := range groups {
		l.groups[g.ID] = g.Label
	}
	for _, t := range tags {
		l.tags[t.ID] = t.Label
	}
	return l
}

// buildCFGPayload constructs the CFG payload (without any framing) from
// the current database state (systems, talkgroups, groups, tags, settings).
// Systems and talkgroups outside grants are left out; nil grants include all.
func buildCFGPayload(ctx context.Context, queries *db.Queries, grants []systemGrant) (map[string]any, error) {
	systems, err := systemConfigs(ctx, queries, grants)
	if err != nil {
		return nil, err
	}
	payload := map[string]any{"systems": systems}
	addDisplaySettings(ctx, queries, payload)
	return payload, nil
}

// cfgBuilder builds the config's systems for one set of grants.
type cfgBuilder struct {
	queries *db.Queries
	grants  []systemGrant
	labels  cfgLabels
}

func systemConfigs(ctx context.Context, queries *db.Queries, grants []systemGrant) ([]sysCfg, error) {
	b := cfgBuilder{queries: queries, grants: grants, labels: loadCFGLabels(ctx, queries)}
	systems, err := queries.ListSystems(ctx)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	out := []sysCfg{} // never nil — serialises as [] not null
	for _, s := range systems {
		if !systemInGrants(grants, s.ID) {
			continue
		}
		tgs, err := b.talkgroups(ctx, s.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, sysCfg{ID: s.ID, SystemID: s.SystemID, Label: s.Label, LedColor: s.Led.String, Talkgroups: tgs})
	}
	return out, nil
}

// talkgroups lists a system's talkgroups that the grants allow.
func (b cfgBuilder) talkgroups(ctx context.Context, systemID int64) ([]tgCfg, error) {
	tgs, err := b.queries.ListTalkgroupsBySystem(ctx, systemID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	out := []tgCfg{}
	for _, tg := range tgs {
		if auth.HasSystemAccess(b.grants, systemID, tg.ID) {
			out = append(out, talkgroupConfig(tg, b.labels))
		}
	}
	return out, nil
}

func talkgroupConfig(tg db.Talkgroup, labels cfgLabels) tgCfg {
	t := tgCfg{ID: tg.ID, TalkgroupID: tg.TalkgroupID, Label: tg.Label.String, Name: tg.Name.String, LedColor: tg.Led.String}
	if tg.GroupID.Valid {
		t.Group = labels.groups[tg.GroupID.Int64]
	}
	if tg.TagID.Valid {
		t.Tag = labels.tags[tg.TagID.Int64]
	}
	if tg.Frequency.Valid {
		freq := tg.Frequency.Int64
		t.Frequency = &freq
	}
	return t
}

// displaySettings are the settings the scanner reads from the config; all
// but keypadBeeps are "true"/"false" switches.
var displaySettings = []string{
	"time12hFormat", "showListenersCount", "keypadBeeps",
	"shareableLinks", "transcriptionEnabled", "liveTranscriptDisplay",
}

// addDisplaySettings copies each display setting that is set into payload.
func addDisplaySettings(ctx context.Context, queries *db.Queries, payload map[string]any) {
	for _, key := range displaySettings {
		s, err := queries.GetSetting(ctx, key)
		switch {
		case err != nil:
		case key == "keypadBeeps":
			payload[key] = s.Value
		default:
			payload[key] = s.Value == "true"
		}
	}
}

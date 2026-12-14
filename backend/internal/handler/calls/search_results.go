package calls

import (
	"context"
	"database/sql"

	"github.com/gin-gonic/gin"
	"github.com/revtex/squelch/internal/db"
	"github.com/revtex/squelch/internal/handler/shared"
)

// resultBuilder turns calls into search results, joining their System and Talkgroup
// labels, group, tag, transcript and the caller's bookmarks. It caches each System,
// Talkgroup, group and tag it reads, so a page costs one lookup per distinct row rather
// than one per call; a failed lookup is retried for the next call.
type resultBuilder struct {
	ctx        context.Context
	queries    *db.Queries
	systems    rowCache[db.System]
	talkgroups rowCache[db.Talkgroup]
	groups     rowCache[string]
	tags       rowCache[string]
	bookmarked map[int64]bool
}

func newResultBuilder(c *gin.Context, queries *db.Queries) *resultBuilder {
	b := &resultBuilder{ctx: c.Request.Context(), queries: queries,
		systems: rowCache[db.System]{}, talkgroups: rowCache[db.Talkgroup]{},
		groups: rowCache[string]{}, tags: rowCache[string]{}, bookmarked: map[int64]bool{}}
	b.loadBookmarks(c)
	return b
}

// loadBookmarks reads the signed-in caller's bookmarks; anonymous callers have none.
func (b *resultBuilder) loadBookmarks(c *gin.Context) {
	uid, ok := callerID(c)
	if !ok {
		return
	}
	bookmarks, err := b.queries.ListBookmarksByUser(b.ctx, sql.NullInt64{Int64: uid, Valid: true})
	if err != nil {
		return
	}
	for _, bm := range bookmarks {
		b.bookmarked[bm.CallID] = true
	}
}

func (b *resultBuilder) results(calls []db.Call) []shared.CallSearchResult {
	results := make([]shared.CallSearchResult, 0, len(calls))
	for _, call := range calls {
		r := callFields(call)
		b.addSystem(&r, call.SystemID)
		if call.TalkgroupID.Valid {
			b.addTalkgroup(&r, call.TalkgroupID.Int64)
		}
		if trn, err := b.queries.GetTranscriptionByCallID(b.ctx, call.ID); err == nil {
			r.Transcript = trn.Text
		}
		r.Bookmarked = b.bookmarked[call.ID]
		results = append(results, r)
	}
	return results
}

// callFields is the result's fields that come from the call itself. SystemID starts as
// the row ID; addSystem replaces it with the System's radio number.
func callFields(call db.Call) shared.CallSearchResult {
	return shared.CallSearchResult{
		ID: call.ID, AudioName: call.AudioName, AudioType: call.AudioType, DateTime: call.DateTime,
		SystemID:  call.SystemID,
		Frequency: optionalInt64(call.Frequency), Duration: optionalInt64(call.Duration),
		Source: optionalInt64(call.Source), ErrorCount: optionalInt64(call.ErrorCount),
		SpikeCount: optionalInt64(call.SpikeCount),
		Site:       call.Site.String, Channel: call.Channel.String, Decoder: call.Decoder.String,
		TalkerAlias: call.TalkerAlias.String,
	}
}

func optionalInt64(n sql.NullInt64) *int64 {
	if !n.Valid {
		return nil
	}
	return &n.Int64
}

func (b *resultBuilder) addSystem(r *shared.CallSearchResult, rowID int64) {
	sys, ok := b.systems.get(rowID, func() (db.System, error) { return b.queries.GetSystem(b.ctx, rowID) })
	if ok {
		r.SystemID, r.SystemLabel = sys.SystemID, sys.Label
	}
}

func (b *resultBuilder) addTalkgroup(r *shared.CallSearchResult, rowID int64) {
	tg, ok := b.talkgroups.get(rowID, func() (db.Talkgroup, error) { return b.queries.GetTalkgroup(b.ctx, rowID) })
	if !ok {
		return
	}
	r.TalkgroupID = tg.TalkgroupID
	r.TalkgroupLabel, r.TalkgroupName, r.TalkgroupLed = tg.Label.String, tg.Name.String, tg.Led.String
	if tg.GroupID.Valid {
		r.TalkgroupGroup, _ = b.groups.get(tg.GroupID.Int64, func() (string, error) {
			g, err := b.queries.GetGroup(b.ctx, tg.GroupID.Int64)
			return g.Label, err
		})
	}
	if tg.TagID.Valid {
		r.TalkgroupTag, _ = b.tags.get(tg.TagID.Int64, func() (string, error) {
			t, err := b.queries.GetTag(b.ctx, tg.TagID.Int64)
			return t.Label, err
		})
	}
}

// rowCache holds rows already read, by row ID.
type rowCache[V any] map[int64]V

// get returns the value cached for id, loading and caching it on a miss; ok is false
// when the load fails, and nothing is cached then.
func (cache rowCache[V]) get(id int64, load func() (V, error)) (V, bool) {
	if v, ok := cache[id]; ok {
		return v, true
	}
	v, err := load()
	if err != nil {
		return v, false
	}
	cache[id] = v
	return v, true
}

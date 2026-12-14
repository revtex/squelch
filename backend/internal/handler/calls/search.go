package calls

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/revtex/squelch/internal/db"
	"github.com/revtex/squelch/internal/handler/shared"
)

// GetCalls handles GET /api/calls — paginated call archive search.
//
//	@Summary		Search calls
//	@Description	Paginated search of the call archive with optional filters. Authentication is optional when the publicAccess setting is enabled; otherwise a valid JWT is required.
//	@Tags			Calls
//	@Security		BearerAuth
//	@Produce		json
//	@Param			system_ids		query	string	false	"CSV system DB IDs (e.g. 1,2,3)"
//	@Param			talkgroup_ids	query	string	false	"CSV talkgroup DB IDs (e.g. 10,11)"
//	@Param			groups			query	string	false	"CSV group labels (e.g. Police,Fire)"
//	@Param			tags				query	string	false	"CSV tag labels (e.g. Law,EMS)"
//	@Param			system_id		query	int		false	"Legacy single system DB ID"
//	@Param			talkgroup_id	query	int		false	"Legacy single talkgroup DB ID"
//	@Param			group			query	string	false	"Legacy single group label"
//	@Param			tag				query	string	false	"Legacy single tag label"
//	@Param			date_from		query	int		false	"Unix timestamp lower bound"
//	@Param			date_to			query	int		false	"Unix timestamp upper bound"
//	@Param			sort			query	string	false	"Sort order: asc or desc"	Enums(asc, desc)	default(desc)
//	@Param			page			query	int		false	"Page number (1-based)"		default(1)
//	@Param			limit			query	int		false	"Results per page (max 100)"	default(25)
//	@Param			bookmarked_only	query	bool	false	"Show only bookmarked calls"
//	@Param			transcript		query	string	false	"Filter by transcript text (partial match)"
//	@Success		200	{object}	CallSearchResponse	"Paginated call results"
//	@Failure		400	{object}	ErrorResponse		"Invalid query parameter"
//	@Failure		401	{object}	ErrorResponse		"Authentication required (publicAccess disabled)"
//	@Failure		500	{object}	ErrorResponse		"Internal server error"
//	@Router			/calls [get]
//	@Router			/v1/calls [get]
func (h *Handler) GetCalls(c *gin.Context) {
	// Anonymous search is allowed only in public-access mode, the same rule
	// as call audio and transcripts.
	if !shared.RequireUserOrPublicAccess(c, h.queries) {
		return
	}
	s, err := h.parseCallSearch(c)
	var found foundCalls
	if err == nil {
		found, err = h.findCalls(c.Request.Context(), s)
	}
	if err != nil {
		writeSearchError(c, err)
		return
	}
	found.scope(shared.LoadUserGrants(c, h.queries), s)
	c.JSON(http.StatusOK, shared.CallSearchResponse{
		Calls: newResultBuilder(c, h.queries).results(found.calls),
		Total: found.total,
	})
}

// foundCalls is one page of matching calls and the number that match in all.
type foundCalls struct {
	calls []db.Call
	total int64
}

// findCalls counts the calls that match and reads the requested page.
func (h *Handler) findCalls(ctx context.Context, s callSearch) (foundCalls, error) {
	f := s.filter
	total, err := h.queries.CountCallsFiltered(ctx, db.CountCallsFilteredParams{
		SystemIdsCsv: f.systemIDs, TalkgroupIdsCsv: f.talkgroupIDs, GroupIdsCsv: f.groupIDs, TagIdsCsv: f.tagIDs,
		DateFrom: f.dateFrom, DateTo: f.dateTo, BookmarkUserID: f.bookmarkUserID, Transcript: f.transcript,
	})
	if err != nil {
		slog.Error("failed to count calls", "error", err)
		return foundCalls{}, err
	}
	calls, err := h.listCalls(ctx, s)
	if err != nil {
		slog.Error("failed to list calls", "error", err)
		return foundCalls{}, err
	}
	return foundCalls{calls: calls, total: total}, nil
}

func (h *Handler) listCalls(ctx context.Context, s callSearch) ([]db.Call, error) {
	f := s.filter
	params := db.ListCallsParams{
		SystemIdsCsv: f.systemIDs, TalkgroupIdsCsv: f.talkgroupIDs, GroupIdsCsv: f.groupIDs, TagIdsCsv: f.tagIDs,
		DateFrom: f.dateFrom, DateTo: f.dateTo, BookmarkUserID: f.bookmarkUserID, Transcript: f.transcript,
		PageOffset: sql.NullInt64{Int64: s.offset(), Valid: true},
		PageSize:   sql.NullInt64{Int64: s.limit, Valid: true},
	}
	if s.ascending {
		return h.queries.ListCallsAsc(ctx, db.ListCallsAscParams(params))
	}
	return h.queries.ListCalls(ctx, params)
}

// scope drops the calls the listener may not see. Admins and anonymous public-access
// callers have nil grants (allow-all). The SQL count does not know about grants, so when
// the page came back short the total is cut to the calls seen so far. This is an
// approximation; an exact count would need the grants in the SQL.
func (f *foundCalls) scope(grants []shared.SystemGrant, s callSearch) {
	if grants == nil {
		return
	}
	allowed := f.calls[:0]
	for _, call := range f.calls {
		if shared.IsGranted(grants, call.SystemID, call.TalkgroupID.Int64) {
			allowed = append(allowed, call)
		}
	}
	f.calls = allowed
	if int64(len(f.calls)) < s.limit {
		f.total = s.offset() + int64(len(f.calls))
	}
}

// writeSearchError answers a search that stopped early: an empty result when a group or
// tag filter names none that exist, a 400 for a bad parameter, else a 500.
func writeSearchError(c *gin.Context, err error) {
	var bad searchParamError
	switch {
	case errors.Is(err, errNoMatch):
		c.JSON(http.StatusOK, shared.CallSearchResponse{Calls: []shared.CallSearchResult{}, Total: 0})
	case errors.As(err, &bad):
		c.JSON(http.StatusBadRequest, gin.H{"error": string(bad)})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
	}
}

package calls

import (
	"cmp"
	"errors"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/revtex/squelch/internal/handler/shared"
)

// callSearch is a parsed GET /calls query.
type callSearch struct {
	filter    callFilter
	page      int64 // 1-based
	limit     int64 // 1 to 100
	ascending bool
}

func (s callSearch) offset() int64 { return (s.page - 1) * s.limit }

// callFilter holds the search's SQL filter arguments; nil leaves a filter out. The ID
// filters are comma-separated row IDs.
type callFilter struct {
	systemIDs, talkgroupIDs, groupIDs, tagIDs    any
	dateFrom, dateTo, bookmarkUserID, transcript any
	grants                                       any // see grantFilter
}

// searchParamError is a query parameter the search refuses; it is the 400's message.
type searchParamError string

func (b searchParamError) Error() string { return string(b) }

// errNoMatch means a group or tag filter named only labels that don't exist, so no call
// can match.
var errNoMatch = errors.New("no group or tag matches")

const (
	defaultSearchLimit = 25
	maxSearchLimit     = 100
)

// parseCallSearch reads the query in the order the search has always checked it: the ID
// filters, the group and tag labels (an unknown-only list ends the search there), then
// the dates, page, limit and sort.
func (h *Handler) parseCallSearch(c *gin.Context) (callSearch, error) {
	var s callSearch
	var err error
	if s.filter, err = h.parseFilter(c); err != nil {
		return s, err
	}
	if s.page, err = positiveParam(c, "page"); err != nil {
		return s, err
	}
	if s.limit, err = positiveParam(c, "limit"); err != nil {
		return s, err
	}
	s.page, s.limit = cmp.Or(s.page, 1), min(cmp.Or(s.limit, defaultSearchLimit), maxSearchLimit)
	s.filter.grants = grantFilter(shared.LoadUserGrants(c, h.queries))
	s.ascending, err = parseSort(c.Query("sort"))
	return s, err
}

func (h *Handler) parseFilter(c *gin.Context) (callFilter, error) {
	var f callFilter
	var err error
	if f.systemIDs, err = idFilter(firstQuery(c, "system_ids", "system_id"), "invalid system_ids"); err != nil {
		return f, err
	}
	if f.talkgroupIDs, err = idFilter(firstQuery(c, "talkgroup_ids", "talkgroup_id"), "invalid talkgroup_ids"); err != nil {
		return f, err
	}
	if err = h.labelFilters(c, &f); err != nil {
		return f, err
	}
	if v := c.Query("transcript"); v != "" {
		f.transcript = v
	}
	if f.dateFrom, err = optionalInt(c, "date_from"); err != nil {
		return f, err
	}
	f.dateTo, err = optionalInt(c, "date_to")
	f.bookmarkUserID = bookmarkFilter(c)
	return f, err
}

// labelFilters turns the group and tag labels into row-ID filters. Unknown labels are
// dropped; a list of only unknown labels is errNoMatch.
func (h *Handler) labelFilters(c *gin.Context, f *callFilter) error {
	ctx := c.Request.Context()
	var err error
	f.groupIDs, err = labelIDs(firstQuery(c, "groups", "group"), func(l string) (int64, error) {
		g, err := h.queries.GetGroupByLabel(ctx, l)
		return g.ID, err
	})
	if err != nil {
		return err
	}
	f.tagIDs, err = labelIDs(firstQuery(c, "tags", "tag"), func(l string) (int64, error) {
		t, err := h.queries.GetTagByLabel(ctx, l)
		return t.ID, err
	})
	return err
}

// labelIDs looks up each label's row ID; lookup fails for a label that doesn't exist.
func labelIDs(raw string, lookup func(label string) (int64, error)) (any, error) {
	labels, _ := csvValues(raw, func(s string) (string, error) { return s, nil })
	ids := make([]int64, 0, len(labels))
	for _, label := range labels {
		if id, err := lookup(label); err == nil {
			ids = append(ids, id)
		}
	}
	if len(labels) > 0 && len(ids) == 0 {
		return nil, errNoMatch
	}
	return csvFilter(ids), nil
}

// firstQuery is the first of the named parameters that is set: the list form, then the
// legacy single-value form.
func firstQuery(c *gin.Context, names ...string) string {
	for _, n := range names {
		if v := c.Query(n); v != "" {
			return v
		}
	}
	return ""
}

func idFilter(raw, invalid string) (any, error) {
	ids, err := csvValues(raw, func(s string) (int64, error) { return strconv.ParseInt(s, 10, 64) })
	if err != nil {
		return nil, searchParamError(invalid)
	}
	return csvFilter(ids), nil
}

// csvValues parses a comma-separated list, skipping blanks and repeats.
func csvValues[T comparable](raw string, parse func(string) (T, error)) ([]T, error) {
	var vals []T
	seen := make(map[T]struct{})
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		v, err := parse(part)
		if err != nil {
			return nil, err
		}
		if _, ok := seen[v]; !ok {
			seen[v] = struct{}{}
			vals = append(vals, v)
		}
	}
	return vals, nil
}

// csvFilter joins IDs for the SQL's comma-separated filter; nil when there are none.
func csvFilter(ids []int64) any {
	if len(ids) == 0 {
		return nil
	}
	parts := make([]string, 0, len(ids))
	for _, v := range ids {
		parts = append(parts, strconv.FormatInt(v, 10))
	}
	return strings.Join(parts, ",")
}

func optionalInt(c *gin.Context, name string) (any, error) {
	v := c.Query(name)
	if v == "" {
		return nil, nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return nil, searchParamError("invalid " + name)
	}
	return n, nil
}

// positiveParam is a parameter that must be a whole number of at least 1; 0 when unset.
func positiveParam(c *gin.Context, name string) (int64, error) {
	v := c.Query(name)
	if v == "" {
		return 0, nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < 1 {
		return 0, searchParamError("invalid " + name)
	}
	return n, nil
}

func parseSort(v string) (ascending bool, err error) {
	switch strings.ToLower(v) {
	case "", "desc":
		return false, nil
	case "asc":
		return true, nil
	default:
		return false, searchParamError("sort must be asc or desc")
	}
}

// bookmarkFilter limits the search to the caller's bookmarks when bookmarked_only is set
// and the caller is signed in; anonymous callers get no such filter.
func bookmarkFilter(c *gin.Context) any {
	if c.Query("bookmarked_only") != "true" {
		return nil
	}
	if uid, ok := callerID(c); ok {
		return uid
	}
	return nil
}

func callerID(c *gin.Context) (int64, bool) {
	v, exists := c.Get("userID")
	if !exists {
		return 0, false
	}
	uid, ok := v.(int64)
	return uid, ok
}

// grantFilter is the caller's grants as the SQL's list of "system:talkgroup" row-ID pairs,
// "system:*" for a whole System. Nil grants (admins, anonymous public access) are nil, which
// allows every call; empty grants are an empty list, which allows none.
func grantFilter(grants []shared.SystemGrant) any {
	if grants == nil {
		return nil
	}
	pairs := make([]string, 0, len(grants))
	for _, g := range grants {
		pairs = append(pairs, grantPairs(g)...)
	}
	return strings.Join(pairs, ",")
}

func grantPairs(g shared.SystemGrant) []string {
	system := strconv.FormatInt(g.ID, 10)
	if len(g.Talkgroups) == 0 {
		return []string{system + ":*"}
	}
	pairs := make([]string, 0, len(g.Talkgroups))
	for _, tg := range g.Talkgroups {
		pairs = append(pairs, system+":"+strconv.FormatInt(tg, 10))
	}
	return pairs
}

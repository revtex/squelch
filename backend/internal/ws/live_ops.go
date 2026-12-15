// Package ws — the admin ops that read live state the admin package
// cannot see: call activity with the hub's listener count, and the
// in-memory log.
package ws

import (
	"context"
	"encoding/json"
	"time"

	"github.com/revtex/squelch/internal/admin"
	"github.com/revtex/squelch/internal/db"
	"github.com/revtex/squelch/internal/logging"
)

// activityRanges are the Overview's time ranges; anything else is refused.
var activityRanges = map[string]time.Duration{
	"24h": 24 * time.Hour,
	"7d":  7 * 24 * time.Hour,
	"30d": 30 * 24 * time.Hour,
}

// activityCutoff reads the optional {"range": "24h"|"7d"|"30d"} parameter
// and returns the unix time the range starts at. No range means 24 h.
func activityCutoff(params json.RawMessage, now time.Time) (int64, error) {
	var p struct {
		Range string `json:"range"`
	}
	if len(params) > 0 && string(params) != "null" {
		if err := json.Unmarshal(params, &p); err != nil {
			return 0, admin.UserError("range must be 24h, 7d or 30d")
		}
	}
	if p.Range == "" {
		p.Range = "24h"
	}
	d, ok := activityRanges[p.Range]
	if !ok {
		return 0, admin.UserError("range must be 24h, 7d or 30d")
	}
	return now.Add(-d).Unix(), nil
}

// sameTimeYesterday is the start of yesterday and this moment's time of
// day yesterday, so today's running count compares like with like.
func sameTimeYesterday(now time.Time) (start, until int64) {
	y, m, d := now.Date()
	start = time.Date(y, m, d-1, 0, 0, 0, 0, now.Location()).Unix()
	until = time.Date(y, m, d-1, now.Hour(), now.Minute(), now.Second(), 0, now.Location()).Unix()
	return start, until
}

// startOfWeek is midnight on the Monday of now's week.
func startOfWeek(now time.Time) int64 {
	y, m, d := now.Date()
	weekday := now.Weekday()
	if weekday == time.Sunday {
		weekday = 7
	}
	return time.Date(y, m, d-int(weekday-time.Monday), 0, 0, 0, 0, now.Location()).Unix()
}

// opActivityStats is the Overview's call counts against now, with the
// server's live state.
func (c *Client) opActivityStats(ctx context.Context, _ json.RawMessage) (any, error) {
	now := time.Now()
	y, m, d := now.Date()
	todayStart := time.Date(y, m, d, 0, 0, 0, 0, now.Location()).Unix()
	yesterdayStart, yesterdayUntil := sameTimeYesterday(now)

	weekStart := startOfWeek(now)

	stats, err := c.hub.queries.GetActivityStats(ctx, db.GetActivityStatsParams{
		TodayStart:     todayStart,
		YesterdayStart: yesterdayStart,
		YesterdayUntil: yesterdayUntil,
		WeekStart:      weekStart,
	})
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"callsToday":      stats.CallsToday,
		"callsYesterday":  stats.CallsYesterday,
		"callsThisWeek":   stats.CallsThisWeek,
		"callsTotal":      stats.CallsTotal,
		"lastCallAt":      stats.LastCallAt,
		"activeListeners": c.hub.ClientCount(),
		"uptime":          int64(time.Since(StartTime).Seconds()),
		"startedAt":       StartTime.Unix(),
		"version":         c.hub.version,
	}, nil
}

func (c *Client) opActivityChart(ctx context.Context, params json.RawMessage) (any, error) {
	cutoff, err := activityCutoff(params, time.Now())
	if err != nil {
		return nil, err
	}
	rows, err := c.hub.queries.GetCallsPerHour(ctx, cutoff)
	if err != nil {
		return nil, err
	}

	buckets := make([]map[string]int64, len(rows))
	for i, r := range rows {
		buckets[i] = map[string]int64{"hour": r.HourBucket, "count": r.CallCount}
	}
	return map[string]any{"buckets": buckets}, nil
}

func (c *Client) opTopTalkgroups(ctx context.Context, params json.RawMessage) (any, error) {
	cutoff, err := activityCutoff(params, time.Now())
	if err != nil {
		return nil, err
	}
	rows, err := c.hub.queries.GetTopTalkgroups(ctx, db.GetTopTalkgroupsParams{
		DateTime: cutoff,
		Limit:    10,
	})
	if err != nil {
		return nil, err
	}

	tgs := make([]map[string]any, len(rows))
	for i, r := range rows {
		tgs[i] = map[string]any{
			"talkgroupId":     r.TalkgroupID.Int64,
			"systemId":        r.SystemID,
			"talkgroupNumber": r.TalkgroupNumber.Int64,
			"talkgroupLabel":  r.TalkgroupLabel.String,
			"talkgroupName":   r.TalkgroupName.String,
			"systemLabel":     r.SystemLabel.String,
			"callCount":       r.CallCount,
		}
	}
	return map[string]any{"talkgroups": tgs}, nil
}

func (c *Client) opLogsQuery(_ context.Context, params json.RawMessage) (any, error) {
	var p struct {
		Level string `json:"level"`
		From  int64  `json:"from"`
		To    int64  `json:"to"`
		Query string `json:"q"`
		Limit int    `json:"limit"`
	}
	if params != nil {
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
	}
	if p.Limit <= 0 || p.Limit > 10_000 {
		p.Limit = 500
	}

	entries := logging.QueryEntries(p.Level, p.From, p.To, p.Query, p.Limit)
	resp := make([]map[string]any, len(entries))
	for i, e := range entries {
		resp[i] = map[string]any{
			"dateTime": e.Time.Unix(),
			"level":    e.Level,
			"message":  e.Message,
			"attrs":    e.Attrs,
		}
	}
	return resp, nil
}

// opLogsCounts counts the in-memory log by level for the range and search
// the list uses, so the level chips show real totals rather than a tally of
// the rows one page happened to load.
func (c *Client) opLogsCounts(_ context.Context, params json.RawMessage) (any, error) {
	var p struct {
		From  int64  `json:"from"`
		To    int64  `json:"to"`
		Query string `json:"q"`
	}
	if params != nil {
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
	}
	counts := logging.CountEntries(p.From, p.To, p.Query)
	all := 0
	for _, n := range counts {
		all += n
	}
	return map[string]int{"all": all, "debug": counts["debug"], "info": counts["info"], "warn": counts["warn"], "error": counts["error"]}, nil
}

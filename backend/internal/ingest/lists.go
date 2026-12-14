package ingest

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"

	"github.com/revtex/squelch/internal/db"
)

// fillFromLists fills what Trunk Recorder sends only inside its sources and frequencies lists:
// the Unit (the first source), the talker alias (the first tag) and the error and spike counts
// (summed over the frequencies). A value the Recorder sent itself is kept.
func (c *Call) fillFromLists() {
	if !c.Source.Valid && c.Sources.Valid {
		c.Source = primarySource(c.Sources.String)
	}
	if !c.ErrorCount.Valid && !c.SpikeCount.Valid && c.Frequencies.Valid {
		c.ErrorCount, c.SpikeCount = errorSpikeCounts(c.Frequencies.String)
	}
	if !c.TalkerAlias.Valid && c.Sources.Valid {
		c.TalkerAlias = firstSourceTag(c.Sources.String)
	}
}

// sourceList reads a sources list, [{"pos":0,"src":12345,"tag":"Unit Name"}, ...].
func sourceList(raw string) []map[string]any {
	var sources []map[string]any
	if err := json.Unmarshal([]byte(raw), &sources); err != nil {
		return nil
	}
	return sources
}

// sourceUnit is an entry's Unit ID, when it has a positive one.
func sourceUnit(entry map[string]any) (int64, bool) {
	src, ok := entry["src"].(float64)
	return int64(src), ok && src > 0
}

// sourceTag is an entry's tag, "" when it has none.
func sourceTag(entry map[string]any) string {
	tag, _ := entry["tag"].(string)
	return tag
}

// primarySource is the first entry's Unit.
func primarySource(raw string) sql.NullInt64 {
	sources := sourceList(raw)
	if len(sources) == 0 {
		return sql.NullInt64{}
	}
	id, ok := sourceUnit(sources[0])
	return sql.NullInt64{Int64: id, Valid: ok}
}

// firstSourceTag is the first non-empty tag in the list.
func firstSourceTag(raw string) sql.NullString {
	for _, entry := range sourceList(raw) {
		if tag := sourceTag(entry); tag != "" {
			return sql.NullString{String: tag, Valid: true}
		}
	}
	return sql.NullString{}
}

// errorSpikeCounts sums errorCount (or error_count) and spikeCount (or spike_count) over a
// frequencies list; both are NULL when no entry has either.
func errorSpikeCounts(raw string) (errs, spikes sql.NullInt64) {
	var freqs []map[string]any
	if err := json.Unmarshal([]byte(raw), &freqs); err != nil {
		return errs, spikes
	}
	found := false
	for _, entry := range freqs {
		e, okE := sumNumbers(entry, "errorCount", "error_count")
		s, okS := sumNumbers(entry, "spikeCount", "spike_count")
		errs.Int64 += e
		spikes.Int64 += s
		found = found || okE || okS
	}
	if !found {
		return sql.NullInt64{}, sql.NullInt64{}
	}
	errs.Valid, spikes.Valid = true, true
	return errs, spikes
}

// sumNumbers adds the entry's numeric values under keys, and says whether it had any.
func sumNumbers(entry map[string]any, keys ...string) (int64, bool) {
	var total int64
	found := false
	for _, k := range keys {
		if f, ok := entry[k].(float64); ok {
			total += int64(f)
			found = true
		}
	}
	return total, found
}

// upsertUnitsFromSources labels every Unit the sources list tags. Entries without a Unit or a
// tag are skipped.
func upsertUnitsFromSources(ctx context.Context, q *db.Queries, systemDBID int64, raw string) {
	for _, entry := range sourceList(raw) {
		id, ok := sourceUnit(entry)
		tag := sourceTag(entry)
		if !ok || tag == "" {
			continue
		}
		if err := q.UpsertUnit(ctx, db.UpsertUnitParams{
			SystemID: systemDBID, UnitID: id, Label: sql.NullString{String: tag, Valid: true},
		}); err != nil {
			slog.Warn("ingest: failed to upsert unit from sources", "unit_id", id, "tag", tag, "error", err)
		}
	}
}

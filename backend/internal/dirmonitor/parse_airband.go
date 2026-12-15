// Package dirmonitor — the RTLSDR-Airband parser: the time, and in
// include_freq mode the frequency, from the file name.
package dirmonitor

import (
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	"github.com/revtex/squelch/internal/db"
)

// reAirbandTimestamp matches RTLSDR-Airband filename timestamps:
//
//	Normal mode:   TEMPLATE_YYYYMMDD_HH.mp3
//	Split mode:    TEMPLATE_YYYYMMDD_HHMMSS.mp3
//	With freq:     TEMPLATE_YYYYMMDD_HHMMSS_FREQ.mp3
var reAirbandTimestamp = regexp.MustCompile(`_(\d{4})(\d{2})(\d{2})_(\d{2})(\d{2})?(\d{2})?(?:_(\d+))?(?:\.[^.]+)?$`)

func parseRTLSDRAirband(dw db.Dirmonitor, triggeredPath string) (*ParsedCall, error) {
	if !isAudioFile(triggeredPath) {
		return nil, nil
	}
	dt, err := modTime(triggeredPath)
	if err != nil {
		return nil, err
	}
	call := &ParsedCall{AudioFilePath: triggeredPath, DateTime: dt}
	if dw.Frequency.Valid {
		call.Frequency = dw.Frequency.Int64
	}
	if m := reAirbandTimestamp.FindStringSubmatch(filepath.Base(triggeredPath)); m != nil {
		applyAirbandName(call, m)
	}
	return call, nil
}

// applyAirbandName applies a matched file name: its time (UTC) when the
// date is valid, and its frequency only when the monitor sets none.
func applyAirbandName(call *ParsedCall, m []string) {
	if t, ok := airbandTime(m); ok {
		call.DateTime = t
	}
	if m[7] != "" && call.Frequency == 0 {
		if f := positiveInt(m[7], 10); f > 0 {
			call.Frequency = f
		}
	}
}

// airbandTime is the file name's time; minutes and seconds may be absent.
func airbandTime(m []string) (time.Time, bool) {
	n := func(s string) int {
		v, _ := strconv.Atoi(s)
		return v
	}
	year, month, day := n(m[1]), n(m[2]), n(m[3])
	if year <= 0 || month < 1 || month > 12 || day < 1 || day > 31 {
		return time.Time{}, false
	}
	return time.Date(year, time.Month(month), day, n(m[4]), n(m[5]), n(m[6]), 0, time.UTC), true
}

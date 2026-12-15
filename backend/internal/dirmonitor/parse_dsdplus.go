// Package dirmonitor — the DSD+ parser: everything comes from the file
// name and the date-named folder it was written into.
package dirmonitor

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/revtex/squelch/internal/db"
)

// Compiled regexes for DSD+ filename parsing.
var (
	reDSDDate   = regexp.MustCompile(`([0-9]+)$`)
	reDSDTime   = regexp.MustCompile(`^([0-9]+)`)
	reDSDSysNum = regexp.MustCompile(`^([0-9]+)-.+$`)
	reDSDNexSys = regexp.MustCompile(`^.([0-9]+)-[0-9]+$`)
	reDSDNexRAN = regexp.MustCompile(`RAN([0-9]+)`)
	reDSDP25Sys = regexp.MustCompile(`^[^.]+\.([^-]+)`)
)

// parseDSDPlus handles DSD+ recordings.
//
// Filename format uses underscore delimiters with bracket-escaped labels:
//
//	HHMMSS_[data]_MODE_CHANNEL_[TALKGROUP label]_[SOURCE label]
//
// Date is extracted from the parent folder name (YYYYMMDD suffix).
// MODE determines how the system ID is decoded from the CHANNEL segment.
func parseDSDPlus(_ db.Dirmonitor, triggeredPath string) (*ParsedCall, error) {
	if !isAudioFile(triggeredPath) {
		return nil, nil
	}
	base := strings.TrimSuffix(filepath.Base(triggeredPath), filepath.Ext(filepath.Base(triggeredPath)))
	dt, ok := dsdDateTime(filepath.Dir(triggeredPath), base)
	if !ok || dt.IsZero() {
		var err error
		if dt, err = modTime(triggeredPath); err != nil {
			return nil, err
		}
	}
	meta := splitDSDPlusMeta(base)
	call := &ParsedCall{AudioFilePath: triggeredPath, DateTime: dt, SystemID: dsdSystemID(meta)}
	applyDSDTalkgroupAndSource(call, meta)
	return call, nil
}

// dsdDateTime is the date from the folder (YYYYMMDD suffix) with the time
// from the file name (HHMMSS prefix), in the server's local time.
func dsdDateTime(dir, base string) (time.Time, bool) {
	d := reDSDDate.FindStringSubmatch(dir)
	t := reDSDTime.FindStringSubmatch(base)
	if len(d) != 2 || len(d[1]) != 8 || len(t) != 2 || len(t[1]) != 6 {
		return time.Time{}, false
	}
	var n [6]int
	for i, s := range []string{d[1][0:4], d[1][4:6], d[1][6:8], t[1][0:2], t[1][2:4], t[1][4:6]} {
		v, err := strconv.Atoi(s)
		if err != nil {
			return time.Time{}, false
		}
		n[i] = v
	}
	return time.Date(n[0], time.Month(n[1]), n[2], n[3], n[4], n[5], 0, time.Now().Location()).UTC(), true
}

// dsdSystemID decodes the system ID from the CHANNEL segment, as MODE says.
func dsdSystemID(meta []string) int64 {
	if len(meta) <= 3 {
		return 0
	}
	switch meta[2] {
	case "ConP(BS)", "DMR(BS)", "P25(BS)":
		return matchedInt(reDSDSysNum, meta[3], 10)
	case "NEXEDGE48(CB)", "NEXEDGE48(CS)", "NEXEDGE48(TB)",
		"NEXEDGE96(CB)", "NEXEDGE96(CS)", "NEXEDGE96(TB)":
		return nexedgeSystemID(meta)
	case "P25":
		return matchedInt(reDSDP25Sys, meta[3], 16)
	}
	return 0
}

// nexedgeSystemID reads the site from the channel, else the RAN after it.
func nexedgeSystemID(meta []string) int64 {
	if reDSDNexSys.MatchString(meta[3]) {
		return matchedInt(reDSDNexSys, meta[3], 10)
	}
	if len(meta) > 4 {
		return matchedInt(reDSDNexRAN, meta[4], 10)
	}
	return 0
}

// applyDSDTalkgroupAndSource reads the second-to-last segment,
// [TGID][optional label] (e.g. "[12345][Fire Dispatch]"), and the source
// unit from the last.
func applyDSDTalkgroupAndSource(call *ParsedCall, meta []string) {
	if len(meta) >= 2 {
		brackets := extractBracketContents(meta[len(meta)-2])
		if len(brackets) > 0 {
			call.TalkgroupID = positiveInt(brackets[0], 10)
		}
		if len(brackets) > 1 && hasAlphanumeric(brackets[1]) {
			call.TalkgroupTitle = brackets[1]
		}
	}
	if brackets := extractBracketContents(meta[len(meta)-1]); len(brackets) > 0 {
		call.Source = positiveInt(brackets[0], 10)
	}
}

// splitDSDPlusMeta splits a DSD+ filename by underscores, treating content
// within square brackets as atomic (not split). Brackets are preserved in
// the returned segments.
func splitDSDPlusMeta(base string) []string {
	meta := []string{""}
	inBracket := false
	ptr := 0
	for i := 0; i < len(base); i++ {
		ch := base[i]
		switch ch {
		case '[':
			inBracket = true
		case ']':
			inBracket = false
		}
		if !inBracket && ch == '_' {
			ptr++
			meta = append(meta, "")
		} else {
			meta[ptr] += string(ch)
		}
	}
	return meta
}

// extractBracketContents collects the text inside each [...] pair in s.
// For "[54241][Fire Dispatch]" it returns ["54241", "Fire Dispatch"].
func extractBracketContents(s string) []string {
	var parts []string
	for {
		openIdx := strings.IndexByte(s, '[')
		if openIdx < 0 {
			break
		}
		closeIdx := strings.IndexByte(s[openIdx+1:], ']')
		if closeIdx < 0 {
			break
		}
		inner := s[openIdx+1 : openIdx+1+closeIdx]
		if len(inner) > 0 {
			parts = append(parts, inner)
		}
		s = s[openIdx+1+closeIdx+1:]
	}
	return parts
}

// hasAlphanumeric reports whether s contains at least one letter or digit.
// Used to filter out labels that are only punctuation/whitespace (e.g. "---").
func hasAlphanumeric(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

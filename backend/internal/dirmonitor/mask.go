// Package dirmonitor — meta-mask token expansion (#DATE, #TIME, #TGLBL, etc.)
// and reverse mask parsing (filename → metadata extraction).
package dirmonitor

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// MaskTokens holds the values available for token substitution in a dir-mask.
type MaskTokens struct {
	Date     string // YYYYMMDD
	Time     string // HHMMSS
	ZTime    string // HHMMSS (zero-padded; same as Time)
	Group    string // talkgroup group label
	SysLabel string // system label
	Tag      string // talkgroup tag label
	TgAFS    string // AFS system identifier
	Unit     string // source unit ID string
	TgLabel  string // talkgroup label
	TgHz     string // frequency in Hz
	TgKHz    string // frequency in kHz
	TgMHz    string // frequency in MHz (X.XXX)
	TgID     string // talkgroup radio ID
	Sys      string // system radio ID
	Hz       string // generic frequency in Hz (non-talkgroup)
	KHz      string // generic frequency in kHz
	MHz      string // generic frequency in MHz
}

// ExpandMask replaces all #TOKEN occurrences in mask with their corresponding
// values from t. Unrecognised tokens are left as-is.
func ExpandMask(mask string, t MaskTokens) string {
	r := strings.NewReplacer(
		"#DATE", t.Date,
		"#ZTIME", t.ZTime,
		"#TIME", t.Time,
		"#GROUP", t.Group,
		"#SYSLBL", t.SysLabel,
		"#TAG", t.Tag,
		"#TGAFS", t.TgAFS,
		"#UNIT", t.Unit,
		"#TGLBL", t.TgLabel,
		"#TGMHZ", t.TgMHz,
		"#TGKHZ", t.TgKHz,
		"#TGHZ", t.TgHz,
		"#TGID", t.TgID,
		"#SYS", t.Sys,
		"#MHZ", t.MHz,
		"#KHZ", t.KHz,
		"#HZ", t.Hz,
		"#TG", t.TgID,
	)
	return r.Replace(mask)
}

// TokensFromCall builds MaskTokens from available call metadata.
func TokensFromCall(callTime time.Time, sysLabel string, sysID int64, tgLabel, groupLabel, tagLabel, unit string, tgID, freqHz int64) MaskTokens {
	utc := callTime.UTC()
	return MaskTokens{
		Date:     utc.Format("20060102"),
		Time:     utc.Format("150405"),
		ZTime:    utc.Format("150405"),
		Group:    groupLabel,
		SysLabel: sysLabel,
		Tag:      tagLabel,
		TgAFS:    "",
		Unit:     unit,
		TgLabel:  tgLabel,
		TgHz:     fmt.Sprintf("%d", freqHz),
		TgKHz:    fmt.Sprintf("%d", freqHz/1000),
		TgMHz:    fmt.Sprintf("%.3f", float64(freqHz)/1_000_000),
		TgID:     fmt.Sprintf("%d", tgID),
		Sys:      fmt.Sprintf("%d", sysID),
		Hz:       fmt.Sprintf("%d", freqHz),
		KHz:      fmt.Sprintf("%d", freqHz/1000),
		MHz:      fmt.Sprintf("%.3f", float64(freqHz)/1_000_000),
	}
}

// ── Reverse mask parsing (filename → metadata) ───────────────────────────────

// reToken matches a mask token: # followed by one or more uppercase letters.
var reToken = regexp.MustCompile(`#[A-Z]+`)

// tokenCapturePattern maps known mask tokens to regex sub-patterns used when
// building a regex from a mask for filename matching.
//
// Text tokens use (.+?) (non-greedy) so that literal separators between tokens
// act as anchors. Numeric tokens use (\d+). Date/time tokens use (\S+?) to
// match compact values that may contain dashes or colons but not spaces.
var tokenCapturePattern = map[string]string{
	"#DATE":   `(\S+?)`,
	"#ZTIME":  `(\S+?)`,
	"#TIME":   `(\S+?)`,
	"#GROUP":  `(.+?)`,
	"#SYSLBL": `(.+?)`,
	"#TAG":    `(.+?)`,
	"#TGAFS":  `(.+?)`,
	"#UNIT":   `(\d+)`,
	"#TGLBL":  `(.+?)`,
	"#TGMHZ":  `([\d.]+)`,
	"#TGKHZ":  `(\d+)`,
	"#TGHZ":   `(\d+)`,
	"#TGID":   `(\d+)`,
	"#SYS":    `(\d+)`,
	"#MHZ":    `([\d.]+)`,
	"#KHZ":    `(\d+)`,
	"#HZ":     `(\d+)`,
	"#TG":     `(\d+)`,
}

// ParseMask converts a mask pattern into a regex, matches it against the
// given filename (without extension), and returns a map of token→value for
// each matched token. Returns nil, false if the mask has no tokens or the
// filename doesn't match.
//
// Example:
//
//	mask = "#DATE_#TIME_#GROUP_#TGLBL_#TG"
//	filename = "2025-08-17_12-15-16_St. Johns County Fire Rescue_A1 Primary (Dispatch)_10000"
//	→ {"#DATE":"2025-08-17", "#TIME":"12-15-16", "#GROUP":"St. Johns County Fire Rescue",
//	   "#TGLBL":"A1 Primary (Dispatch)", "#TG":"10000"}, true
func ParseMask(mask, filename string) (map[string]string, bool) {
	re, names := maskRegexp(mask)
	if re == nil {
		return nil, false
	}
	subs := re.FindStringSubmatch(filename)
	if subs == nil {
		return nil, false
	}
	result := make(map[string]string, len(names))
	for i, name := range names {
		if i+1 < len(subs) {
			result[name] = subs[i+1]
		}
	}
	return result, true
}

// maskRegexp builds the regex a mask matches file names with, and the
// tokens its groups capture in order. It is nil for a mask with no tokens.
func maskRegexp(mask string) (*regexp.Regexp, []string) {
	locs := reToken.FindAllStringIndex(mask, -1)
	if len(locs) == 0 {
		return nil, nil
	}
	var pattern strings.Builder
	var names []string
	pattern.WriteString("^")
	lastEnd := 0
	for _, loc := range locs {
		// Literal text between tokens (separators like _ or -) is escaped.
		pattern.WriteString(regexp.QuoteMeta(mask[lastEnd:loc[0]]))
		token := mask[loc[0]:loc[1]]
		if p, ok := tokenCapturePattern[token]; ok {
			pattern.WriteString(p)
			names = append(names, token)
		} else {
			pattern.WriteString(regexp.QuoteMeta(token)) // unknown token: literal
		}
		lastEnd = loc[1]
	}
	pattern.WriteString(regexp.QuoteMeta(mask[lastEnd:]) + "$")
	re, err := regexp.Compile(pattern.String())
	if err != nil {
		return nil, nil
	}
	return re, names
}

// ApplyMaskValues fills zero-valued fields in call with values extracted from
// mask token matching. Non-zero fields (already set by the parser or config
// overrides) are never overwritten — except DateTime, which is replaced when
// the mask provides both #DATE and #TIME because the mask timestamp is more
// accurate than file ModTime.
func ApplyMaskValues(call *ParsedCall, values map[string]string) {
	v := maskValues(values)
	v.applyIDs(call)
	v.applyLabels(call)
	v.applyFrequency(call)
	v.applyDateTime(call)
}

// maskValues are the values a file name gave for each token.
type maskValues map[string]string

// applyIDs fills the talkgroup (#TGID, #TG, then #TGAFS), system and unit.
func (v maskValues) applyIDs(call *ParsedCall) {
	if call.TalkgroupID == 0 {
		call.TalkgroupID = v.firstPositive("#TGID", "#TG")
	}
	if call.SystemID == 0 {
		call.SystemID = v.firstPositive("#SYS")
	}
	if call.TalkgroupID == 0 {
		call.TalkgroupID = v.afsTalkgroup()
	}
	if call.Source == 0 {
		call.Source = v.firstPositive("#UNIT")
	}
}

// firstPositive is the first of tokens holding a positive number, or 0.
func (v maskValues) firstPositive(tokens ...string) int64 {
	for _, tok := range tokens {
		if n := positiveInt(v[tok], 10); n > 0 {
			return n
		}
	}
	return 0
}

// afsTalkgroup decodes #TGAFS, AFS format DD-DDD as a<<7|b<<3|c, or 0.
func (v maskValues) afsTalkgroup() int64 {
	s, ok := v["#TGAFS"]
	if !ok || len(s) != 6 || s[2] != '-' {
		return 0
	}
	a, errA := strconv.Atoi(s[:2])
	b, errB := strconv.Atoi(s[3:5])
	c, errC := strconv.Atoi(s[5:])
	if errA != nil || errB != nil || errC != nil {
		return 0
	}
	return int64(a<<7 | b<<3 | c)
}

// applyLabels fills the system label, talkgroup title, group and tag. A
// group or tag of "-" means none.
func (v maskValues) applyLabels(call *ParsedCall) {
	for _, f := range []struct {
		dst         *string
		token       string
		dashIsEmpty bool
	}{
		{&call.SystemLabel, "#SYSLBL", false},
		{&call.TalkgroupTitle, "#TGLBL", false},
		{&call.TalkgroupGroup, "#GROUP", true},
		{&call.TalkgroupTag, "#TAG", true},
	} {
		s := v[f.token]
		if *f.dst == "" && (!f.dashIsEmpty || s != "-") {
			*f.dst = s
		}
	}
}

// maskFrequencyTokens are tried in order. #TGHZ, #TGKHZ and #TGMHZ set both
// Frequency AND TalkgroupID (matching rdio-scanner behaviour for
// conventional systems where the frequency identifies the talkgroup);
// #HZ, #KHZ and #MHZ set Frequency only.
var maskFrequencyTokens = []struct {
	token  string
	mult   float64
	setsTG bool
}{
	{"#HZ", 1, false}, {"#TGHZ", 1, true},
	{"#KHZ", 1000, false}, {"#TGKHZ", 1000, true},
	{"#MHZ", 1_000_000, false}, {"#TGMHZ", 1_000_000, true},
}

// applyFrequency fills the frequency from the first frequency token given.
func (v maskValues) applyFrequency(call *ParsedCall) {
	if call.Frequency != 0 {
		return
	}
	for _, f := range maskFrequencyTokens {
		hz := v.hz(f.token, f.mult)
		if hz <= 0 {
			continue
		}
		call.Frequency = int64(hz)
		if f.setsTG && call.TalkgroupID == 0 {
			call.TalkgroupID = int64(hz / 1000)
		}
		return
	}
}

// hz is the token's frequency in Hz: a whole number of Hz, or a decimal
// number of kHz or MHz. It is 0 when the token is absent or not positive.
func (v maskValues) hz(token string, mult float64) float64 {
	s, ok := v[token]
	if !ok {
		return 0
	}
	if mult == 1 {
		return float64(positiveInt(s, 10))
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f <= 0 {
		return 0
	}
	return f * mult
}

// applyDateTime replaces the time when the mask gave a date and a time
// (#TIME, else #ZTIME): it is more accurate than the file's.
func (v maskValues) applyDateTime(call *ParsedCall) {
	dateStr, hasDate := v["#DATE"]
	timeStr, hasTime := v["#TIME"]
	if !hasTime {
		timeStr, hasTime = v["#ZTIME"]
	}
	if !hasDate || !hasTime {
		return
	}
	if t, ok := parseMaskDateTime(dateStr, timeStr); ok {
		call.DateTime = t
	}
}

// parseMaskDateTime parses date and time strings extracted from a mask match.
// Handles common formats by stripping separators (-, /, :, .) and parsing
// as YYYYMMDDHHMMSS. Returns the parsed time in local timezone.
func parseMaskDateTime(dateStr, timeStr string) (time.Time, bool) {
	strip := strings.NewReplacer("-", "", "/", "", ":", "", ".", "")
	d := strip.Replace(dateStr)
	t := strip.Replace(timeStr)

	if len(d) != 8 {
		return time.Time{}, false
	}
	// Pad short time values (e.g. HHMM → HHMM00).
	for len(t) < 6 {
		t += "0"
	}

	parsed, err := time.ParseInLocation("20060102150405", d+t[:6], time.Now().Location())
	if err != nil {
		return time.Time{}, false
	}
	return parsed, true
}

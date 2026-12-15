// Package dirmonitor — what every Recorder parser shares: ParsedCall, the
// parser for each monitor type, and small helpers. Each Recorder's own
// parser is in its parse_<recorder>.go file.
package dirmonitor

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/revtex/squelch/internal/db"
)

// ParsedCall is the normalised metadata extracted by a recorder-specific parser.
type ParsedCall struct {
	AudioFilePath  string    // absolute path to audio file on disk
	SidecarPath    string    // absolute path to companion metadata file (e.g. .json); "" if none
	DateTime       time.Time // call timestamp
	SystemID       int64     // radio system ID (0 = unknown)
	SystemLabel    string    // radio system label (used when SystemID is unknown)
	TalkgroupID    int64     // radio talkgroup ID (0 = unknown)
	TalkgroupTitle string    // talkgroup label / alpha tag from metadata
	TalkgroupName  string    // talkgroup description / name; "" if unknown
	TalkgroupTag   string    // talkgroup tag category label (e.g. "Law Dispatch"); "" if unknown
	TalkgroupGroup string    // talkgroup group label (e.g. "Police"); "" if unknown
	Frequency      int64     // Hz; 0 if unknown
	Duration       int64     // ms; 0 if unknown
	Source         int64     // source unit ID; 0 if unknown
	SourcesJSON    string    // JSON array string; "" if unknown
	FreqsJSON      string    // JSON array string; "" if unknown
	PatchesJSON    string    // JSON array string; "" if unknown
	Site           string    // receiver site name; "" if unknown
	Channel        string    // channel identifier; "" if unknown
	Decoder        string    // decoder type (e.g. "P25 Phase 1"); "" if unknown
}

// ParseFunc parses a newly detected file for a given dirmonitor config.
// It may return (nil, nil) when the file should be ignored (e.g. a sidecar
// whose matching audio has not yet arrived).
type ParseFunc func(dw db.Dirmonitor, triggeredPath string) (*ParsedCall, error)

// audioExtensions is the set of recognised audio file extensions (lower-case).
var audioExtensions = map[string]bool{
	".mp3":  true,
	".wav":  true,
	".m4a":  true,
	".aac":  true,
	".ogg":  true,
	".flac": true,
	".opus": true,
}

// isAudioFile returns true when path has a recognised audio extension.
func isAudioFile(path string) bool {
	return audioExtensions[strings.ToLower(filepath.Ext(path))]
}

// parserForType returns the ParseFunc for the given recorder type string.
// Unrecognised types fall back to parseGeneric.
func parserForType(recorderType string) ParseFunc {
	switch strings.ToLower(recorderType) {
	case "trunk-recorder":
		return parseTrunkRecorder
	case "sdrtrunk", "sdr-trunk":
		return parseSDRTrunk
	case "rtlsdr-airband":
		return parseRTLSDRAirband
	case "dsdplus":
		return parseDSDPlus
	case "proscan":
		return parseProScan
	default:
		return parseGeneric
	}
}

// parseProScan reads nothing from ProScan's files yet: the time is the
// file's, and a mask can supply the rest.
func parseProScan(dw db.Dirmonitor, triggeredPath string) (*ParsedCall, error) {
	return parseGeneric(dw, triggeredPath)
}

// parseGeneric takes any audio file, timed by its modification time.
func parseGeneric(_ db.Dirmonitor, triggeredPath string) (*ParsedCall, error) {
	if !isAudioFile(triggeredPath) {
		return nil, nil
	}
	dt, err := modTime(triggeredPath)
	if err != nil {
		return nil, err
	}
	return &ParsedCall{AudioFilePath: triggeredPath, DateTime: dt}, nil
}

// modTime is when the file was last written, the time of last resort.
func modTime(path string) (time.Time, error) {
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}, err
	}
	return info.ModTime(), nil
}

// positiveInt parses s in base, or returns 0 when it is not a positive number.
func positiveInt(s string, base int) int64 {
	v, err := strconv.ParseInt(s, base, 64)
	if err != nil || v <= 0 {
		return 0
	}
	return v
}

// matchedInt is re's first group in s as a positive number in base, or 0.
func matchedInt(re *regexp.Regexp, s string, base int) int64 {
	m := re.FindStringSubmatch(s)
	if len(m) < 2 {
		return 0
	}
	return positiveInt(m[1], base)
}

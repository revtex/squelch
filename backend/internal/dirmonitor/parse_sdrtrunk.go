// Package dirmonitor — the SDRTrunk parser: the MP3's ID3 tags, else a
// <system>_<talkgroup>_<unix>.<ext> file name.
package dirmonitor

import (
	"log/slog"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/revtex/squelch/internal/db"
)

// Compiled regexes for SDR Trunk ID3 tag parsing.
var (
	reSDRArtist  = regexp.MustCompile(`^([0-9]+) ?(.*)$`)
	reSDRDate    = regexp.MustCompile(`Date:([^;]+);`)
	reSDRFreq    = regexp.MustCompile(`Frequency:([0-9]+);`)
	reSDRSystem  = regexp.MustCompile(`System:([^;]+);`)
	reSDRSite    = regexp.MustCompile(`Site:([^;]+);`)
	reSDRChannel = regexp.MustCompile(`Channel:([^;]+);`)
	reSDRDecoder = regexp.MustCompile(`Decoder:([^;]+);`)
	reSDRTgID    = regexp.MustCompile(`([0-9]+)`)
)

// parseSDRTrunk parses SDR Trunk recordings. It first attempts to read
// metadata from MP3 ID3v2 tags (Artist, Comment, Title). If tag reading
// fails or the file is not an MP3, it falls back to filename pattern
// parsing: <systemID>_<talkgroupID>_<unixTs>.<ext>
func parseSDRTrunk(dw db.Dirmonitor, triggeredPath string) (*ParsedCall, error) {
	if !isAudioFile(triggeredPath) {
		return nil, nil
	}
	call, tagged := sdrTrunkFromTags(triggeredPath)
	if tagged {
		slog.Debug("dirmonitor: sdrtrunk parsed ID3 tags", "system", call.SystemLabel, "talkgroup", call.TalkgroupID, "freq", call.Frequency)
	} else {
		slog.Debug("dirmonitor: sdrtrunk ID3 tags not found, using filename fallback", "file", triggeredPath)
		applySDRFileName(call, triggeredPath)
	}
	if call.DateTime.IsZero() {
		dt, err := modTime(triggeredPath)
		if err != nil {
			return nil, err
		}
		call.DateTime = dt
	}
	// The monitor's frequency takes precedence. Its fixed System and Talkgroup are applied
	// at ingest (destination), which can look up their radio numbers.
	if dw.Frequency.Valid {
		call.Frequency = dw.Frequency.Int64
	}
	return call, nil
}

// applySDRFileName reads <systemID>_<talkgroupID>_<unixTs> from the name.
func applySDRFileName(call *ParsedCall, path string) {
	name := filepath.Base(path)
	parts := strings.SplitN(strings.TrimSuffix(name, filepath.Ext(name)), "_", 3)
	if len(parts) != 3 {
		return
	}
	call.SystemID, _ = strconv.ParseInt(parts[0], 10, 64)
	call.TalkgroupID, _ = strconv.ParseInt(parts[1], 10, 64)
	if ts := positiveInt(parts[2], 10); ts > 0 {
		call.DateTime = time.Unix(ts, 0)
	}
}

// sdrTrunkFromTags reads what SDRTrunk writes into an MP3's ID3 tags. It
// reports whether any of it was usable; the call is never nil.
func sdrTrunkFromTags(path string) (*ParsedCall, bool) {
	call := &ParsedCall{AudioFilePath: path}
	if strings.ToLower(filepath.Ext(path)) != ".mp3" {
		return call, false
	}
	m := readID3File(path)
	if m == nil {
		return call, false
	}
	tagged := applySDRArtist(call, m.artist)
	tagged = applySDRComment(call, m.comment) || tagged
	tagged = applySDRTitle(call, m.title) || tagged
	return call, tagged
}

// applySDRArtist reads the Artist, "<sourceID> [optional unit label]".
func applySDRArtist(call *ParsedCall, artist string) bool {
	if v := matchedInt(reSDRArtist, artist, 10); v > 0 {
		call.Source = v
		return true
	}
	return false
}

// applySDRComment reads the Comment,
// "Date:YYYY-MM-DD HH:MM:SS.mmm;Frequency:NNNNN;System:label;Site:..;Channel:..;Decoder:..;".
func applySDRComment(call *ParsedCall, comment string) bool {
	tagged := applySDRDate(call, comment)
	if v := matchedInt(reSDRFreq, comment, 10); v > 0 {
		call.Frequency = v
		tagged = true
	}
	for _, f := range []struct {
		re  *regexp.Regexp
		dst *string
	}{
		{reSDRSystem, &call.SystemLabel},
		{reSDRSite, &call.Site},
		{reSDRChannel, &call.Channel},
		{reSDRDecoder, &call.Decoder},
	} {
		if m := f.re.FindStringSubmatch(comment); len(m) == 2 && strings.TrimSpace(m[1]) != "" {
			*f.dst = strings.TrimSpace(m[1])
			tagged = true
		}
	}
	return tagged
}

// applySDRDate reads the comment's Date, written in the server's local time.
func applySDRDate(call *ParsedCall, comment string) bool {
	m := reSDRDate.FindStringSubmatch(comment)
	if len(m) != 2 {
		return false
	}
	t, err := time.ParseInLocation("2006-01-02 15:04:05.999", m[1], time.Now().Location())
	if err != nil {
		return false
	}
	call.DateTime = t.UTC()
	return true
}

// applySDRTitle reads the Title: the talkgroup ID (its first number) and
// the talkgroup's name after it, without quotes.
func applySDRTitle(call *ParsedCall, title string) bool {
	m := reSDRTgID.FindStringSubmatch(title)
	if len(m) < 2 {
		return false
	}
	name := strings.TrimSpace(strings.Trim(strings.TrimSpace(strings.TrimPrefix(title, m[1])), "\""))
	if name != "" {
		call.TalkgroupTitle = name
	}
	if v := positiveInt(m[1], 10); v > 0 {
		call.TalkgroupID = v
		return true
	}
	return false
}

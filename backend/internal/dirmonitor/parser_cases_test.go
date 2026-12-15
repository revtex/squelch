package dirmonitor

import (
	"database/sql"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/revtex/squelch/internal/db"
)

// ── ID3 tags as SDRTrunk writes them ─────────────────────────────────────────

// syncsafe encodes n in 4 bytes of 7 bits each, as ID3v2 sizes are.
func syncsafe(n int) []byte {
	return []byte{byte(n >> 21 & 0x7f), byte(n >> 14 & 0x7f), byte(n >> 7 & 0x7f), byte(n & 0x7f)}
}

// id3Frame builds one frame; v2.4 sizes are syncsafe, v2.3 plain big-endian.
func id3Frame(version byte, id string, body []byte) []byte {
	size := []byte{byte(len(body) >> 24), byte(len(body) >> 16), byte(len(body) >> 8), byte(len(body))}
	if version == 4 {
		size = syncsafe(len(body))
	}
	f := append([]byte(id), size...)
	f = append(f, 0, 0) // flags
	return append(f, body...)
}

// id3Tag wraps frames in an ID3v2 header and ten bytes of padding.
func id3Tag(version byte, frames ...[]byte) []byte {
	var body []byte
	for _, f := range frames {
		body = append(body, f...)
	}
	body = append(body, make([]byte, 10)...)
	return append(append([]byte{'I', 'D', '3', version, 0, 0}, syncsafe(len(body))...), body...)
}

func latin1Text(s string) []byte { return append([]byte{0}, s...) }

func utf16Text(s string, littleEndian bool) []byte {
	b := []byte{1, 0xFE, 0xFF}
	if littleEndian {
		b = []byte{1, 0xFF, 0xFE}
	}
	for _, r := range s {
		if littleEndian {
			b = append(b, byte(r), byte(r>>8))
		} else {
			b = append(b, byte(r>>8), byte(r))
		}
	}
	return b
}

// commText is a COMM frame body: encoding, language, empty description, text.
func commText(s string) []byte { return append([]byte{0, 'e', 'n', 'g', 0}, s...) }

func writeMP3(t *testing.T, dir, name string, tag []byte) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, append(tag, fakeAudioData()...), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

const sdrComment = "Date:2025-08-17 12:15:16.250;Frequency:851012500;System:County P25;Site:North;Channel:3;Decoder:P25 Phase 1;"

func sdrWant(path string) ParsedCall {
	return ParsedCall{
		AudioFilePath:  path,
		DateTime:       time.Date(2025, 8, 17, 12, 15, 16, 250e6, time.Local).UTC(),
		SystemLabel:    "County P25",
		TalkgroupID:    52198,
		TalkgroupTitle: "Fire Dispatch",
		Frequency:      851012500,
		Source:         1234567,
		Site:           "North",
		Channel:        "3",
		Decoder:        "P25 Phase 1",
	}
}

func TestParseSDRTrunk_ID3Tags(t *testing.T) {
	long := sdrComment + strings.Repeat(" ", 150) // over 127 bytes: syncsafe and plain sizes differ
	cases := []struct {
		name string
		tag  []byte
	}{
		{"v2.3 latin-1", id3Tag(3,
			id3Frame(3, "TPE1", latin1Text("1234567 Engine 5")),
			id3Frame(3, "TXXX", latin1Text("ignored")),
			id3Frame(3, "TIT2", latin1Text(`52198 "Fire Dispatch"`)),
			id3Frame(3, "COMM", commText(sdrComment)))},
		{"v2.4 utf-16 little-endian", id3Tag(4,
			id3Frame(4, "TPE1", utf16Text("1234567", true)),
			id3Frame(4, "TIT2", utf16Text(`52198 "Fire Dispatch"`, true)),
			id3Frame(4, "COMM", commText(long)))},
		{"v2.3 utf-16 big-endian", id3Tag(3,
			id3Frame(3, "TPE1", utf16Text("1234567", false)),
			id3Frame(3, "TIT2", utf16Text(`52198 "Fire Dispatch"`, false)),
			id3Frame(3, "COMM", commText(sdrComment)))},
		{"v2.3 utf-8", id3Tag(3,
			id3Frame(3, "TPE1", append([]byte{3}, "1234567"...)),
			id3Frame(3, "TIT2", append([]byte{3}, `52198 "Fire Dispatch"`...)),
			id3Frame(3, "COMM", commText(sdrComment)))},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := writeMP3(t, t.TempDir(), "rec.mp3", tc.tag)
			got, err := parseSDRTrunk(db.Dirmonitor{}, path)
			if err != nil {
				t.Fatal(err)
			}
			if want := sdrWant(path); !reflect.DeepEqual(*got, want) {
				t.Errorf("parsed\n got %+v\nwant %+v", *got, want)
			}
		})
	}
}

// The monitor's frequency wins over the tag's.
func TestParseSDRTrunk_MonitorFrequencyWins(t *testing.T) {
	path := writeMP3(t, t.TempDir(), "rec.mp3", id3Tag(3, id3Frame(3, "COMM", commText(sdrComment))))
	got, err := parseSDRTrunk(db.Dirmonitor{Frequency: sql.NullInt64{Int64: 155000000, Valid: true}}, path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Frequency != 155000000 || got.SystemLabel != "County P25" {
		t.Errorf("frequency = %d, system = %q", got.Frequency, got.SystemLabel)
	}
}

// Tags with nothing SDRTrunk wrote fall back to the file name.
func TestParseSDRTrunk_UselessTagsFallBackToFileName(t *testing.T) {
	for _, tc := range []struct {
		name string
		tag  []byte
	}{
		{"artist not a unit", id3Tag(3, id3Frame(3, "TPE1", latin1Text("unknown")))},
		{"only other frames", id3Tag(3, id3Frame(3, "TALB", latin1Text("album")))},
		{"no tag", []byte("not an id3 header")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := writeMP3(t, t.TempDir(), "12_345_1700000000.mp3", tc.tag)
			got, err := parseSDRTrunk(db.Dirmonitor{}, path)
			if err != nil {
				t.Fatal(err)
			}
			want := ParsedCall{AudioFilePath: path, DateTime: time.Unix(1700000000, 0), SystemID: 12, TalkgroupID: 345}
			if !reflect.DeepEqual(*got, want) {
				t.Errorf("parsed\n got %+v\nwant %+v", *got, want)
			}
		})
	}
}

func TestDecodeUTF16_NoBOMIsBigEndian(t *testing.T) {
	if got := decodeUTF16([]byte{0, 'O', 0, 'K', 0, 0, 0, 'X'}); got != "OK" {
		t.Errorf("decodeUTF16 = %q, want OK (stops at the NUL)", got)
	}
}

// ── DSD+ system IDs by mode ──────────────────────────────────────────────────

func TestParseDSDPlus_SystemIDByMode(t *testing.T) {
	cases := []struct {
		name, file string
		sys        int64
	}{
		{"base station", "120000_[x]_DMR(BS)_12-34_[100]_[200].wav", 12},
		{"NXDN site", "120000_[x]_NEXEDGE48(CB)_.123-45_[100]_[200].wav", 123},
		{"NXDN RAN fallback", "120000_[x]_NEXEDGE96(TB)_foo_RAN7_[100]_[200].wav", 7},
		{"P25 hex", "120000_[x]_P25_BEE00.1A3-1_[100]_[200].wav", 0x1A3},
		{"unknown mode", "120000_[x]_FOO_12-34_[100]_[200].wav", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "20250817")
			if err := os.Mkdir(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, tc.file)
			if err := os.WriteFile(path, fakeAudioData(), 0o644); err != nil {
				t.Fatal(err)
			}
			got, err := parseDSDPlus(db.Dirmonitor{}, path)
			if err != nil {
				t.Fatal(err)
			}
			want := ParsedCall{AudioFilePath: path, DateTime: time.Date(2025, 8, 17, 12, 0, 0, 0, time.Local).UTC(),
				SystemID: tc.sys, TalkgroupID: 100, Source: 200}
			if !reflect.DeepEqual(*got, want) {
				t.Errorf("parsed\n got %+v\nwant %+v", *got, want)
			}
		})
	}
}

// ── mask tokens not covered elsewhere ────────────────────────────────────────

func TestApplyMaskValues_SystemLabelAndHz(t *testing.T) {
	call := &ParsedCall{}
	ApplyMaskValues(call, map[string]string{"#SYSLBL": "County", "#HZ": "851012500"})
	if call.SystemLabel != "County" || call.Frequency != 851012500 || call.TalkgroupID != 0 {
		t.Errorf("call = %+v; want the label and frequency, and no talkgroup from #HZ", call)
	}
}

func TestApplyMaskValues_TGHzSetsTalkgroupFromKHz(t *testing.T) {
	call := &ParsedCall{}
	ApplyMaskValues(call, map[string]string{"#TGKHZ": "155340"})
	if call.Frequency != 155340000 || call.TalkgroupID != 155340 {
		t.Errorf("call = %+v", call)
	}
}

func TestApplyMaskValues_ZTimeStandsInForTime(t *testing.T) {
	call := &ParsedCall{}
	ApplyMaskValues(call, map[string]string{"#DATE": "2025-08-17", "#ZTIME": "12:15"})
	if want := time.Date(2025, 8, 17, 12, 15, 0, 0, time.Local); !call.DateTime.Equal(want) {
		t.Errorf("DateTime = %v, want %v", call.DateTime, want)
	}
}

// Package dirmonitor — the Trunk Recorder parser: a JSON sidecar beside
// each recording, whichever of the two arrives last.
package dirmonitor

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/revtex/squelch/internal/db"
)

// maxSidecarBytes caps a sidecar read so a crafted file can't exhaust memory.
const maxSidecarBytes = 1 << 20 // 1 MiB

// trunkRecorderSidecar mirrors the JSON sidecar written by Trunk Recorder.
type trunkRecorderSidecar struct {
	StartTime            int64           `json:"start_time"`
	CallLength           float64         `json:"call_length"`
	Freq                 int64           `json:"freq"`
	Talkgroup            int64           `json:"talkgroup"`
	ShortName            string          `json:"short_name"`
	TalkgroupTag         string          `json:"talkgroup_tag"`
	TalkgroupAlphaTag    string          `json:"talkgroup_alpha_tag"`
	TalkgroupDescription string          `json:"talkgroup_description"`
	TalkgroupGroup       string          `json:"talkgroup_group"`
	SourceNum            int64           `json:"source_num"`
	SrcList              json.RawMessage `json:"srcList"`
	FreqList             json.RawMessage `json:"freqList"`
	PatchedTalkgroups    json.RawMessage `json:"patched_talkgroups"`
	// sys_num is not present in current Trunk Recorder JSON output,
	// but we keep it for backward compatibility with older versions.
	SysNum int64 `json:"sys_num"`
}

// parseTrunkRecorder handles both JSON sidecars and audio files.
//
//   - JSON triggered  →  parse sidecar, find matching audio; return nil if audio absent.
//   - Audio triggered →  look for .json sidecar; return nil if sidecar absent.
func parseTrunkRecorder(_ db.Dirmonitor, triggeredPath string) (*ParsedCall, error) {
	jsonPath, audioPath := trunkRecorderPair(triggeredPath)
	if jsonPath == "" {
		return nil, nil
	}
	sc, err := readTrunkRecorderSidecar(jsonPath)
	if err != nil || sc == nil {
		return nil, err
	}
	slog.Debug("dirmonitor: parsed trunk-recorder sidecar",
		"system", sc.ShortName, "talkgroup", sc.Talkgroup, "freq", sc.Freq)
	return sc.call(audioPath, jsonPath), nil
}

// trunkRecorderPair names the sidecar and audio for the triggering file,
// or "" for both when there is nothing to read yet: a sidecar whose audio
// has not arrived, or a file of neither kind.
func trunkRecorderPair(triggeredPath string) (jsonPath, audioPath string) {
	stem := triggeredPath[:len(triggeredPath)-len(filepath.Ext(triggeredPath))]
	switch {
	case strings.ToLower(filepath.Ext(triggeredPath)) == ".json":
		if audio := findAudioSibling(stem); audio != "" {
			return triggeredPath, audio
		}
	case isAudioFile(triggeredPath):
		return stem + ".json", triggeredPath
	}
	return "", ""
}

// readTrunkRecorderSidecar reads and decodes the sidecar; nil, nil means it
// has not been written yet and the caller will retry when it arrives.
func readTrunkRecorderSidecar(path string) (*trunkRecorderSidecar, error) {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxSidecarBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxSidecarBytes {
		return nil, fmt.Errorf("sidecar file too large (max %d bytes)", maxSidecarBytes)
	}
	var sc trunkRecorderSidecar
	if err := json.Unmarshal(data, &sc); err != nil {
		return nil, err
	}
	return &sc, nil
}

func (sc *trunkRecorderSidecar) call(audioPath, jsonPath string) *ParsedCall {
	return &ParsedCall{
		AudioFilePath:  audioPath,
		SidecarPath:    jsonPath,
		DateTime:       time.Unix(sc.StartTime, 0),
		SystemID:       sc.SysNum,
		SystemLabel:    sc.ShortName,
		TalkgroupID:    sc.Talkgroup,
		TalkgroupTitle: sc.label(),
		TalkgroupName:  sc.TalkgroupDescription,
		TalkgroupTag:   sc.TalkgroupTag,
		TalkgroupGroup: sc.TalkgroupGroup,
		Frequency:      sc.Freq,
		Duration:       int64(sc.CallLength * 1000),
		Source:         sc.SourceNum,
		SourcesJSON:    rawOrEmpty(sc.SrcList),
		FreqsJSON:      rawOrEmpty(sc.FreqList),
		PatchesJSON:    rawOrEmpty(sc.PatchedTalkgroups),
	}
}

// label is talkgroup_alpha_tag, the human-readable label (e.g. "Metro PD
// Dispatch"). talkgroup_tag is the category (e.g. "Law Dispatch"), which
// older sidecars without an alpha tag used as the label.
func (sc *trunkRecorderSidecar) label() string {
	if sc.TalkgroupAlphaTag != "" {
		return sc.TalkgroupAlphaTag
	}
	return sc.TalkgroupTag
}

// findAudioSibling looks for an audio file sharing base with stem.
func findAudioSibling(stem string) string {
	for ext := range audioExtensions {
		p := stem + ext
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// rawOrEmpty converts a json.RawMessage to a string, returning "" for null/empty.
func rawOrEmpty(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	return string(raw)
}

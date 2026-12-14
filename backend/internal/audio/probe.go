package audio

import (
	"context"
	"log/slog"
	"math"
	"os/exec"
	"strconv"
	"strings"
)

// ProbeDurationMs uses ffprobe to read the length of an audio file, in milliseconds, the
// unit a Call's duration is stored in. Returns 0 if ffprobe is unavailable, the file cannot
// be probed, or the length is not positive.
func ProbeDurationMs(ctx context.Context, filePath string) int64 {
	cmd := exec.CommandContext(ctx, "ffprobe",
		"-v", "error",
		"-show_entries", "format=duration",
		"-of", "default=noprint_wrappers=1:nokey=1",
		filePath,
	)
	out, err := cmd.Output()
	if err != nil {
		slog.Debug("audio: ffprobe duration failed", "path", filePath, "error", err)
		return 0
	}
	ms := secondsToMs(string(out))
	if ms == 0 {
		slog.Debug("audio: ffprobe returned non-positive duration", "path", filePath, "output", string(out))
	}
	return ms
}

// secondsToMs turns ffprobe's length in seconds ("2.043000") into whole milliseconds, 0
// when it is not a positive number.
func secondsToMs(seconds string) int64 {
	f, err := strconv.ParseFloat(strings.TrimSpace(seconds), 64)
	if err != nil || f <= 0 || math.IsInf(f, 0) {
		return 0
	}
	return int64(math.Round(f * 1000))
}

package audio

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestSecondsToMs(t *testing.T) {
	cases := map[string]int64{
		"2.043000\n": 2043, "2": 2000, "0.0004": 0, "0.0006": 1, "": 0, "N/A": 0, "-1.5": 0, "0": 0, "inf": 0,
	}
	for in, want := range cases {
		if got := secondsToMs(in); got != want {
			t.Errorf("secondsToMs(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestProbeDurationMsReadsMilliseconds(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe not installed")
	}
	path := filepath.Join(t.TempDir(), "tone.wav")
	gen := exec.CommandContext(context.Background(), "ffmpeg", "-loglevel", "error",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=2.5", "-ac", "1", "-ar", "8000", path)
	if out, err := gen.CombinedOutput(); err != nil {
		t.Fatalf("make test audio: %v: %s", err, out)
	}
	if got := ProbeDurationMs(context.Background(), path); got != 2500 {
		t.Errorf("ProbeDurationMs = %d, want 2500 for a 2.5 s recording", got)
	}
	if got := ProbeDurationMs(context.Background(), filepath.Join(t.TempDir(), "missing.wav")); got != 0 {
		t.Errorf("ProbeDurationMs(missing) = %d, want 0", got)
	}
}

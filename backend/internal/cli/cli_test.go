package cli

import (
	"path/filepath"
	"testing"

	"github.com/revtex/squelch/internal/config"
)

// A test run keeps the CLI's token in its own folder and talks to the test server, never
// to an installed copy.
func TestTestRunKeepsTheCLIApart(t *testing.T) {
	scratch := t.TempDir()
	t.Setenv(config.TestDirVar, scratch)
	t.Setenv("SQUELCH_SERVER", "")
	if got := tokenPath(); got != filepath.Join(scratch, tokenFileName) {
		t.Errorf("tokenPath() = %q, want it inside %s", got, scratch)
	}
	if got := resolveServerURL(); got != config.DefaultServerURL() {
		t.Errorf("resolveServerURL() = %q, want the test server %q", got, config.DefaultServerURL())
	}
}

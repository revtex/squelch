package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTestDir_OnlyAbsoluteValuesCount(t *testing.T) {
	scratch := t.TempDir()
	cases := map[string]string{
		"":                 "",
		"relative/dir":     "",
		scratch:            scratch,
		scratch + "/./sub": filepath.Join(scratch, "sub"),
	}
	for value, want := range cases {
		t.Setenv(TestDirVar, value)
		if got := TestDir(); got != want {
			t.Errorf("%s=%q: TestDir() = %q, want %q", TestDirVar, value, got, want)
		}
	}
}

func TestDefaults_OutsideATestRun(t *testing.T) {
	t.Setenv(TestDirVar, "")
	if got := TestPath("squelch.db", "fallback.db"); got != "fallback.db" {
		t.Errorf("TestPath = %q, want the fallback", got)
	}
	if DefaultListen() != defaultListen || DefaultServerURL() != defaultServerURL {
		t.Errorf("defaults = %q, %q; want the installed copy's", DefaultListen(), DefaultServerURL())
	}
}

func TestDefaults_InATestRun(t *testing.T) {
	scratch := t.TempDir()
	t.Setenv(TestDirVar, scratch)
	if got := TestPath("squelch.db", "fallback.db"); got != filepath.Join(scratch, "squelch.db") {
		t.Errorf("TestPath = %q, want it inside %s", got, scratch)
	}
	if DefaultListen() == defaultListen || DefaultServerURL() == defaultServerURL {
		t.Error("a test run uses the installed copy's address, so it could reach that copy")
	}
}

func TestPrepareTestDir_CreatesTheFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "run")
	t.Setenv(TestDirVar, dir)
	if err := prepareTestDir(); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		t.Fatalf("test folder not created: %v", err)
	}
}

func TestRefuseInTestRun(t *testing.T) {
	refused := [][]string{
		{"setup"}, {"upgrade", "--install-binary", "/x"},
		{"--service", "install"}, {"-service=stop"}, {"--db-file", "a.db", "--service=uninstall"},
	}
	allowed := [][]string{
		nil, {"--listen", ":9000"}, {"service", "doctor"}, {"help", "setup"}, {"config", "validate"},
	}
	t.Setenv(TestDirVar, t.TempDir())
	for _, args := range refused {
		if RefuseInTestRun(args) == nil {
			t.Errorf("%q was allowed in a test run", args)
		}
	}
	for _, args := range allowed {
		if err := RefuseInTestRun(args); err != nil {
			t.Errorf("%q was refused: %v", args, err)
		}
	}
	t.Setenv(TestDirVar, "")
	if err := RefuseInTestRun([]string{"setup"}); err != nil {
		t.Errorf("setup refused outside a test run: %v", err)
	}
}

package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// The test-run switch. Setting SQUELCH_CONFIG_DIR to an absolute scratch folder makes a
// test run:
//   - the database, recordings, JSON config, ACME cache and CLI token default to that folder;
//   - the server listens on its own loopback port and the CLI talks to it there, so a test
//     run never reaches an installed copy;
//   - commands that change the system (setup, upgrade, --service) refuse to run.
//
// TestDir is the only place that reads the variable; an empty or relative value counts as
// unset. Paths given explicitly by flag, environment or JSON file still win.

// TestDirVar names the variable that makes a test run.
const TestDirVar = "SQUELCH_CONFIG_DIR"

const (
	defaultListen    = ":3022"
	testListen       = "127.0.0.1:3023"
	defaultServerURL = "http://localhost:3022"
	testServerURL    = "http://localhost:3023"
)

// TestDir returns the test run's folder, or "" when this isn't a test run.
func TestDir() string {
	if dir := os.Getenv(TestDirVar); filepath.IsAbs(dir) {
		return filepath.Clean(dir)
	}
	return ""
}

// TestPath returns name inside the test run's folder, or fallback outside a test run.
func TestPath(name, fallback string) string {
	if dir := TestDir(); dir != "" {
		return filepath.Join(dir, name)
	}
	return fallback
}

// DefaultListen returns the server's default listen address.
func DefaultListen() string {
	if TestDir() != "" {
		return testListen
	}
	return defaultListen
}

// DefaultServerURL returns the server the CLI talks to when none is given.
func DefaultServerURL() string {
	if TestDir() != "" {
		return testServerURL
	}
	return defaultServerURL
}

// recordingsDefault returns the default recordings folder: the running executable's
// folder, or one inside the test run's folder, which it creates first.
func recordingsDefault() (string, error) {
	if err := prepareTestDir(); err != nil {
		return "", err
	}
	exePath, err := os.Executable()
	if err != nil {
		exePath = "."
	}
	return TestPath("recordings", filepath.Dir(exePath)), nil
}

// prepareTestDir creates the test run's folder, so the database can be opened inside it.
func prepareTestDir() error {
	dir := TestDir()
	if dir == "" {
		return nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create %s folder: %w", TestDirVar, err)
	}
	return nil
}

// RefuseInTestRun returns an error when args ask for a change to the system (installing,
// upgrading or controlling the service) during a test run, and nil otherwise.
func RefuseInTestRun(args []string) error {
	action := systemChange(args)
	if action == "" || TestDir() == "" {
		return nil
	}
	return fmt.Errorf("%q changes the system, so it is refused in a test run (%s is set)", action, TestDirVar)
}

// systemChange names the system-changing command in args, or returns "".
func systemChange(args []string) string {
	if len(args) > 0 && (args[0] == "setup" || args[0] == "upgrade") {
		return args[0]
	}
	for i, arg := range args {
		name, value, hasValue := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		if !strings.HasPrefix(arg, "-") || name != "service" {
			continue
		}
		if !hasValue && i+1 < len(args) {
			value = args[i+1]
		}
		return "--service " + value
	}
	return ""
}

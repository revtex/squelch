package main

import (
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/kardianos/service"
	"github.com/revtex/squelch/internal/config"
)

// upgradeRun is one `squelch upgrade`: the new binary, where it goes, and the service.
type upgradeRun struct {
	source, target string
	svc            service.Service
	running        bool
	statusText     string
}

// runUpgrade replaces the installed binary, stopping the service around the copy when it
// was running.
func runUpgrade(args []string) int {
	r, ok := newUpgradeRun(args)
	if !ok {
		return 1
	}
	for _, step := range []func() bool{r.stop, r.copy, r.start} {
		if !step() {
			return 1
		}
	}
	r.printDone()
	return 0
}

func newUpgradeRun(args []string) (*upgradeRun, bool) {
	fs := flag.NewFlagSet("upgrade", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	binary := fs.String("binary", "", "Path to new Squelch executable (defaults to current executable)")
	installBinary := fs.String("install-binary", config.DefaultBinaryPath, "Installed Squelch executable path")
	configFile := fs.String("config", config.DefaultConfigFile, "Path to JSON config file")
	if err := fs.Parse(args); err != nil {
		return nil, false
	}
	source, ok := upgradeSource(*binary)
	if !ok {
		return nil, false
	}
	r := &upgradeRun{source: source, target: *installBinary}
	return r, r.connect([]string{"--config", *configFile})
}

// upgradeSource is the binary to install: --binary, or the running one.
func upgradeSource(binary string) (string, bool) {
	if source := strings.TrimSpace(binary); source != "" {
		return source, true
	}
	exePath, err := executablePathFn()
	if err != nil {
		slog.Error("upgrade: failed to resolve current executable", "error", err)
		return "", false
	}
	return exePath, true
}

// connect finds the installed service; upgrading needs one.
func (r *upgradeRun) connect(serviceArgs []string) bool {
	svc, err := newServiceControllerFn(serviceArgs, r.target)
	if err != nil {
		slog.Error("upgrade: failed to initialize service controller", "error", err)
		return false
	}
	installed, running, statusText := serviceState(svc)
	if !installed {
		slog.Error("upgrade: service is not installed")
		fmt.Println("Run 'squelch setup' first.")
		return false
	}
	r.svc, r.running, r.statusText = svc, running, statusText
	return true
}

func (r *upgradeRun) stop() bool {
	if !r.running {
		return true
	}
	if err := serviceControlFn(r.svc, "stop"); err != nil {
		slog.Error("upgrade: failed to stop service", "error", err)
		return false
	}
	return true
}

func (r *upgradeRun) copy() bool {
	if err := copyBinary(r.source, r.target); err != nil {
		slog.Error("upgrade: failed to copy executable", "source", r.source, "target", r.target, "error", err)
		return false
	}
	return true
}

func (r *upgradeRun) start() bool {
	if !r.running {
		return true
	}
	if err := serviceControlFn(r.svc, "start"); err != nil {
		slog.Error("upgrade: failed to start service", "error", err)
		return false
	}
	return true
}

func (r *upgradeRun) printDone() {
	fmt.Println("Squelch upgrade completed.")
	fmt.Printf("- source executable: %s\n", r.source)
	fmt.Printf("- installed executable: %s\n", r.target)
	fmt.Printf("- previous service status: %s\n", r.statusText)
	if r.running {
		fmt.Println("- service restarted")
	} else {
		fmt.Println("- service was stopped and remains stopped")
	}
}

// runConfigValidate checks a JSON config file.
func runConfigValidate(args []string) int {
	fs := flag.NewFlagSet("config validate", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	configFile := fs.String("config", config.DefaultConfigFile, "Path to JSON config file")
	if err := fs.Parse(args); err != nil {
		return 1
	}
	if *configFile == config.DefaultConfigFile && !pathExists(*configFile) {
		slog.Error("config file not found", "path", *configFile)
		fmt.Println("Pass a config path via --config /path/to/squelch.json")
		return 1
	}
	if err := config.ValidateJSONFile(*configFile); err != nil {
		slog.Error("config validation failed", "path", *configFile, "error", err)
		return 1
	}
	fmt.Printf("Config is valid: %s\n", *configFile)
	return 0
}

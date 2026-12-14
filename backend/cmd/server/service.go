package main

import (
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/kardianos/service"
	"github.com/revtex/squelch/internal/config"
)

// The service manager, the service control call and the running binary's path, replaced in
// tests.
var (
	newServiceControllerFn = newServiceController
	serviceControlFn       = service.Control
	executablePathFn       = os.Executable
)

// serviceConfig is the service definition, with the command line it runs.
func serviceConfig(args []string) *service.Config {
	return &service.Config{
		Name:        "squelch",
		DisplayName: "Squelch",
		Description: "Squelch Radio Call Manager",
		Arguments:   args,
	}
}

func newServiceController(args []string, executable string) (service.Service, error) {
	svcConfig := serviceConfig(args)
	svcConfig.Executable = executable
	return service.New(&program{}, svcConfig)
}

// serviceState reports whether the service is installed and running, and a status word.
func serviceState(svc service.Service) (installed bool, running bool, statusText string) {
	status, err := svc.Status()
	if err != nil {
		msg := strings.ToLower(err.Error())
		if strings.Contains(msg, "not installed") || strings.Contains(msg, "no such") || strings.Contains(msg, "could not be found") {
			return false, false, "not installed"
		}
		return true, false, "unknown"
	}
	switch status {
	case service.StatusRunning:
		return true, true, "running"
	case service.StatusStopped:
		return true, false, "stopped"
	case service.StatusUnknown:
		fallthrough
	default:
		return true, false, "unknown"
	}
}

// runServiceDoctor prints the service's state and what to do next.
func runServiceDoctor() int {
	svc, err := newServiceControllerFn(nil, config.DefaultBinaryPath)
	if err != nil {
		slog.Error("service doctor: failed to initialize service controller", "error", err)
		return 1
	}
	installed, running, statusText := serviceState(svc)
	fmt.Println("Squelch Service Doctor")
	fmt.Printf("- installed: %t\n", installed)
	fmt.Printf("- running:   %t\n", running)
	fmt.Printf("- status:    %s\n", statusText)
	fmt.Printf("- default config path: %s\n", config.DefaultConfigFile)
	fmt.Printf("- default executable path: %s\n", config.DefaultBinaryPath)
	switch {
	case !installed:
		fmt.Println("- hint: install with 'squelch setup' or 'squelch --service install --config /path/to/squelch.json'")
		return 0
	case !running:
		fmt.Println("- hint: start with 'squelch --service start'")
	}
	fmt.Println("- hint: validate config with 'squelch config validate --config /path/to/squelch.json'")
	return 0
}

// Flags left out of a saved service command line: one-off actions and secrets.
var (
	transientValueFlags = map[string]bool{"service": true, "admin-password": true, "encryption-key": true, "encryption-key-file": true}
	transientBoolFlags  = map[string]bool{"config-save": true, "version": true}
)

// serviceArguments returns startup arguments to persist in service definitions.
// It strips transient flags that should not be saved (service control, admin password reset, etc.).
func serviceArguments(args []string) []string {
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		name, hasValue := flagName(args[i])
		switch {
		case transientValueFlags[name]:
			// Skip this flag and, in the separate-argument form, its value.
			if !hasValue && i+1 < len(args) {
				i++
			}
		case transientBoolFlags[name]:
		default:
			out = append(out, args[i])
		}
	}
	return out
}

// flagName returns the name of a flag argument, and whether it carries its value (=value).
// The flag package accepts -name and --name, each optionally with =value. Anything else,
// including "--", has no name.
func flagName(arg string) (name string, hasValue bool) {
	if len(arg) < 2 || arg[0] != '-' || arg == "--" {
		return "", false
	}
	name = strings.TrimPrefix(strings.TrimPrefix(arg, "-"), "-")
	name, _, hasValue = strings.Cut(name, "=")
	return name, hasValue
}

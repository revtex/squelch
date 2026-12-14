// Package main is the entry point for the Squelch server.
//
//	@title			Squelch API
//	@version		1.0	(overridden at runtime with the binary's build version)
//	@description	Radio call manager API — real-time audio streaming, call management, and admin CRUD.
//
//	@BasePath	/api
//
//	@securityDefinitions.apikey	BearerAuth
//	@in							header
//	@name						Authorization
//	@description				Paste the value exactly as copied (already includes Bearer prefix)
//
//	@securityDefinitions.apikey	APIKeyAuth
//	@in							header
//	@name						X-API-Key
//	@description				API key for call upload endpoints
//
//	@securityDefinitions.apikey	BearerAPIKey
//	@in							header
//	@name						Authorization
//	@description				Upload API key as "Bearer <key>" (the /api/v1 call upload endpoints)
package main

import (
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/kardianos/service"
	"github.com/revtex/squelch/internal/cli"
	"github.com/revtex/squelch/internal/config"
)

// main runs a local command when one is given, then loads the configuration and runs the
// server as a service (or in the foreground). The start-up itself is program.run, in
// startup.go.
func main() {
	handleStartCommands()
	cfg := loadConfig()
	// CLI subcommands (login, logout, config-get, etc.) run before the server starts.
	if cli.Run() {
		return
	}
	runService(cfg)
}

// loadConfig loads the configuration, and handles --version and --config-save, which exit.
func loadConfig() *config.Config {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load configuration", "error", err)
		os.Exit(1)
	}
	if cfg.ShowVersion {
		fmt.Printf("squelch %s\n", config.Version)
		os.Exit(0)
	}
	if cfg.ConfigSave {
		if err := cfg.SaveJSON(); err != nil {
			slog.Error("failed to save configuration", "error", err)
			os.Exit(1)
		}
		fmt.Printf("Configuration saved to %s\n", cfg.ConfigFile)
		os.Exit(0)
	}
	return cfg
}

// runService handles --service (install, uninstall, start, stop, restart), or runs the
// server, which works both in the foreground and under the service manager.
func runService(cfg *config.Config) {
	svc, err := service.New(&program{cfg: cfg}, serviceConfig(serviceArguments(os.Args[1:])))
	if err != nil {
		slog.Error("failed to create service", "error", err)
		os.Exit(1)
	}
	if cfg.Service != "" {
		if err := service.Control(svc, cfg.Service); err != nil {
			slog.Error("service control failed", "action", cfg.Service, "error", err)
			os.Exit(1)
		}
		fmt.Printf("Service action %q completed successfully\n", cfg.Service)
		os.Exit(0)
	}
	if err := svc.Run(); err != nil {
		slog.Error("service run failed", "error", err)
		os.Exit(1)
	}
}

// handleStartCommands refuses system changes in a test run (SQUELCH_CONFIG_DIR), then runs
// the local commands that finish before the server starts.
func handleStartCommands() {
	if err := config.RefuseInTestRun(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "squelch:", err)
		os.Exit(2)
	}
	handleLocalSetupCommands()
}

// handleLocalSetupCommands runs a local command and exits with its status, when the
// arguments name one.
func handleLocalSetupCommands() {
	if run := localCommand(os.Args[1:]); run != nil {
		os.Exit(run())
	}
}

// localCommand returns the local command args name (help, setup, upgrade, config validate,
// service doctor), or nil when they name none.
func localCommand(args []string) func() int {
	first, second := word(args, 0), word(args, 1)
	switch {
	case first == "help":
		return func() int { return config.RunHelp(second) }
	case first == "setup":
		return func() int { return runSetup(args[1:]) }
	case first == "upgrade":
		return func() int { return runUpgrade(args[1:]) }
	case first == "config" && second == "validate":
		return func() int { return runConfigValidate(args[2:]) }
	case first == "service" && second == "doctor":
		return runServiceDoctor
	}
	return nil
}

// word returns args[i], or "" past the end.
func word(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return ""
}

// stopWait is how long Stop waits for the graceful shutdown before letting the process end:
// the servers get ten seconds to finish their requests, and the services a little more.
const stopWait = 30 * time.Second

// program implements the kardianos/service.Interface. Start makes both channels before the
// run starts, so Stop, which kardianos calls on SIGINT or SIGTERM or a service stop, can use
// them without a race.
type program struct {
	cfg      *config.Config
	stopping chan struct{} // closed by Stop: the run shuts down
	done     chan struct{} // closed when the run has shut down
}

func (p *program) Start(_ service.Service) error {
	p.stopping = make(chan struct{})
	p.done = make(chan struct{})
	go p.runOrExit()
	return nil
}

// Stop asks the run to shut down and waits for it, so the servers drain, the services stop and
// the database closes before kardianos returns from Run and the process ends.
func (p *program) Stop(_ service.Service) error {
	close(p.stopping)
	select {
	case <-p.done:
	case <-time.After(stopWait):
		slog.Warn("server: shutdown is taking too long; exiting", "waited", stopWait)
	}
	return nil
}

// runOrExit runs the server. A run that fails, to start or later (a listener that cannot
// bind), exits with status 1 after run's deferred cleanup (the log file, the database) has run.
func (p *program) runOrExit() {
	if err := p.run(); err != nil {
		os.Exit(1)
	}
	close(p.done)
}

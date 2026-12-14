package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/kardianos/service"
	"github.com/revtex/squelch/internal/config"
)

// setupOptions are `squelch setup`'s flags.
type setupOptions struct {
	listen, dbFile, recordingsDir, configFile, installBinary string
	interactive, force                                       bool
}

// serviceArgs is the command line the installed service runs with.
func (o setupOptions) serviceArgs() []string {
	return []string{"--config", o.configFile}
}

func parseSetupFlags(args []string) (*setupOptions, error) {
	fs := flag.NewFlagSet("setup", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	listen := fs.String("listen", "127.0.0.1:3022", "HTTP listen address")
	dbFile := fs.String("db-file", config.DefaultDBFile, "SQLite database file path")
	recordingsDir := fs.String("recordings-dir", config.DefaultRecordingsDir, "Directory for call audio recordings")
	configFile := fs.String("config", config.DefaultConfigFile, "Path to JSON config file")
	installBinary := fs.String("install-binary", config.DefaultBinaryPath, "Path where Squelch executable is installed")
	interactive := fs.Bool("interactive", false, "Prompt for setup values interactively")
	force := fs.Bool("force", false, "Overwrite/reinstall when setup already exists")
	err := fs.Parse(args)
	return &setupOptions{
		listen: *listen, dbFile: *dbFile, recordingsDir: *recordingsDir, configFile: *configFile,
		installBinary: *installBinary, interactive: *interactive, force: *force,
	}, err
}

// setupRun is one `squelch setup`: its options and the service it installs.
type setupRun struct {
	opts      setupOptions
	svc       service.Service
	installed bool
}

// runSetup writes the config, installs the binary and the service, and starts it.
func runSetup(args []string) int {
	opts, err := parseSetupFlags(args)
	if err != nil {
		return 1
	}
	if proceed, ok := confirmSetup(opts); !proceed {
		return exitCode(ok)
	}
	r, ok := newSetupRun(*opts)
	if !ok || r == nil {
		return exitCode(ok)
	}
	for _, step := range []func() bool{r.makeDirs, r.writeConfig, r.installExecutable, r.installService} {
		if !step() {
			return 1
		}
	}
	r.printDone()
	return 0
}

// exitCode is 0 for success and 1 for failure.
func exitCode(ok bool) int {
	if ok {
		return 0
	}
	return 1
}

// confirmSetup asks for the values in interactive mode. proceed is false when the user
// cancelled (ok) or the prompt failed (not ok).
func confirmSetup(opts *setupOptions) (proceed, ok bool) {
	if !opts.interactive {
		return true, true
	}
	proceed, err := runInteractiveSetup(os.Stdin, os.Stdout, opts)
	if err != nil {
		slog.Error("setup: interactive prompt failed", "error", err)
		return false, false
	}
	if !proceed {
		fmt.Println("Setup cancelled.")
	}
	return proceed, true
}

// newSetupRun connects to the service manager. It returns a nil run when Squelch is already
// set up and --force wasn't given, after saying so.
func newSetupRun(opts setupOptions) (*setupRun, bool) {
	svc, err := newServiceControllerFn(opts.serviceArgs(), opts.installBinary)
	if err != nil {
		slog.Error("setup: failed to initialize service controller", "error", err)
		return nil, false
	}
	installed, running, statusText := serviceState(svc)
	configExists, dbExists := pathExists(opts.configFile), pathExists(opts.dbFile)
	if (configExists || dbExists || installed) && !opts.force {
		fmt.Println("Squelch appears to already be set up.")
		fmt.Printf("- config file: %s (exists=%t)\n", opts.configFile, configExists)
		fmt.Printf("- database file: %s (exists=%t)\n", opts.dbFile, dbExists)
		fmt.Printf("- service status: installed=%t running=%t (%s)\n", installed, running, statusText)
		fmt.Println("No changes were made. Use --force to overwrite/reinstall.")
		fmt.Println("Next steps: squelch service doctor, squelch config validate --config <path>")
		return nil, true
	}
	return &setupRun{opts: opts, svc: svc, installed: installed}, true
}

func (r *setupRun) makeDirs() bool {
	dirs := []struct {
		path, what string
		mode       os.FileMode
	}{
		{filepath.Dir(r.opts.configFile), "config", 0o755},
		{filepath.Dir(r.opts.dbFile), "database", 0o700}, // the database holds secrets
		{r.opts.recordingsDir, "recordings", 0o755},
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d.path, d.mode); err != nil {
			slog.Error("setup: failed to create "+d.what+" directory", "error", err)
			return false
		}
	}
	return true
}

func (r *setupRun) writeConfig() bool {
	startupCfg := &config.Config{
		Listen:        r.opts.listen,
		DBFile:        r.opts.dbFile,
		RecordingsDir: r.opts.recordingsDir,
		ConfigFile:    r.opts.configFile,
	}
	if err := startupCfg.SaveJSON(); err != nil {
		slog.Error("setup: failed to write config file", "error", err)
		return false
	}
	if err := config.ValidateJSONFile(r.opts.configFile); err != nil {
		slog.Error("setup: config validation failed", "error", err)
		return false
	}
	return true
}

func (r *setupRun) installExecutable() bool {
	exePath, err := executablePathFn()
	if err != nil {
		slog.Error("setup: failed to resolve current executable", "error", err)
		return false
	}
	if err := installBinaryTo(exePath, r.opts.installBinary); err != nil {
		slog.Error("setup: failed to install executable", "source", exePath, "target", r.opts.installBinary, "error", err)
		return false
	}
	return true
}

// installService reinstalls the service under --force, installs it when missing, and
// starts it.
func (r *setupRun) installService() bool {
	if r.opts.force && r.installed {
		_ = serviceControlFn(r.svc, "stop")
		if err := serviceControlFn(r.svc, "uninstall"); err != nil {
			slog.Error("setup: failed to uninstall existing service", "error", err)
			return false
		}
		r.installed = false
	}
	if !r.installed {
		if err := serviceControlFn(r.svc, "install"); err != nil {
			slog.Error("setup: failed to install service", "error", err)
			return false
		}
	}
	if err := serviceControlFn(r.svc, "start"); err != nil {
		slog.Error("setup: failed to start service", "error", err)
		return false
	}
	return true
}

func (r *setupRun) printDone() {
	fmt.Println("Squelch setup completed.")
	fmt.Printf("- executable: %s\n", r.opts.installBinary)
	fmt.Printf("- config file: %s\n", r.opts.configFile)
	fmt.Printf("- service args: %s\n", strings.Join(r.opts.serviceArgs(), " "))
	fmt.Println("- verify: curl -f http://127.0.0.1:3022/api/health")
	fmt.Println("- doctor: squelch service doctor")
}

// runInteractiveSetup prompts for each path, keeping the current value on an empty answer,
// then asks to proceed.
func runInteractiveSetup(in io.Reader, out io.Writer, opts *setupOptions) (bool, error) {
	reader := bufio.NewReader(in)
	fmt.Fprintln(out, "Squelch interactive setup")
	prompts := []struct {
		label string
		value *string
	}{
		{"Listen address", &opts.listen},
		{"Database file", &opts.dbFile},
		{"Recordings directory", &opts.recordingsDir},
		{"Config file", &opts.configFile},
		{"Install executable path", &opts.installBinary},
	}
	for _, p := range prompts {
		answer, err := promptWithDefault(reader, out, p.label, *p.value)
		if err != nil {
			return false, err
		}
		*p.value = answer
	}
	answer, err := promptWithDefault(reader, out, "Proceed with setup? [y/N]", "n")
	answer = strings.ToLower(strings.TrimSpace(answer))
	return err == nil && (answer == "y" || answer == "yes"), err
}

func promptWithDefault(reader *bufio.Reader, out io.Writer, label, def string) (string, error) {
	fmt.Fprintf(out, "%s [%s]: ", label, def)
	line, err := reader.ReadString('\n')
	if err != nil && err != io.EOF {
		return "", err
	}
	line = strings.TrimSpace(line)
	if line == "" {
		return def, nil
	}
	return line, nil
}

func pathExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

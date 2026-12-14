package main

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/revtex/squelch/internal/audio"
	"github.com/revtex/squelch/internal/config"
	"github.com/revtex/squelch/internal/connections"
	"github.com/revtex/squelch/internal/db"
	"github.com/revtex/squelch/internal/downstream"
	"github.com/revtex/squelch/internal/geoip"
	"github.com/revtex/squelch/internal/handler/routes"
	"github.com/revtex/squelch/internal/logging"
	"github.com/revtex/squelch/internal/seed"
	"github.com/revtex/squelch/internal/webhook"
)

// errStartup reports a failed start. Each step logs the reason before returning it.
var errStartup = errors.New("server failed to start")

// server is one run of the server: the configuration, what start-up has found, and the
// services it has started. deps collects everything the routes need as start-up goes.
type server struct {
	cfg  *config.Config
	deps routes.Deps
	boot bootSettings

	router      *gin.Engine
	geoDB       *geoip.DB
	transcriber *audio.TranscriberManager
	connHistory *connections.History
	conns       *connections.Registry
	downstream  *downstream.Service
	webhooks    *webhook.Service
}

// run starts every service, serves until a signal or a server error, then shuts down. The
// order of the steps matters: backend/cmd/AGENTS.md says why.
func (p *program) run() error {
	if err := applyTimezone(p.cfg.Timezone); err != nil {
		return err
	}
	configureLogging(p.cfg.DBFile)
	defer logging.CloseLogFile()

	s := &server{cfg: p.cfg}
	sqlDB, err := s.openDatabase()
	if err != nil {
		return err
	}
	defer sqlDB.Close()
	for _, step := range []func() error{s.seed, s.applyAdminPassword, s.resolveEncryptionKey,
		s.announce, s.checkSecrets, s.loadIPBlocks, s.buildRouter} {
		if err := step(); err != nil {
			return err
		}
	}
	return s.runUntilStopped(p)
}

// runUntilStopped starts the services in order, serves, and shuts down on Stop, a signal or a
// server error; it returns the server error. Long-lived components stop when its context ends.
// The steps that take no context build or reload services from stored settings without
// starting anything.
func (s *server) runUntilStopped(p *program) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go stopOn(ctx, p.stopping, stop)
	s.startAudioServices(ctx)
	s.enableTranscription()
	s.startCallServices(ctx)
	s.newForwarding()
	s.startServices(ctx)
	srv, tlsSrv, err := s.serve(ctx, stop)
	s.shutdown(srv, tlsSrv)
	return err
}

// stopOn cancels the run when stopping closes, and returns when the run's context ends.
func stopOn(ctx context.Context, stopping <-chan struct{}, stop context.CancelFunc) {
	select {
	case <-stopping:
		stop()
	case <-ctx.Done():
	}
}

// applyTimezone sets the zone recorder timestamps are read in.
func applyTimezone(timezone string) error {
	if timezone == "" {
		return nil
	}
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		slog.Error("invalid timezone", "timezone", timezone, "error", err)
		return errStartup
	}
	time.Local = loc
	return nil
}

// configureLogging logs to a file beside the database. Earlier logs are loaded into the ring
// buffer first, so the admin's log page shows them straight away.
func configureLogging(dbFile string) {
	logFilePath := strings.TrimSuffix(dbFile, ".db") + ".log"
	logging.LoadHistoricalLogs(logFilePath)
	if os.Getenv("SQUELCH_ENV") == "development" {
		logging.Configure(true, logFilePath)
		return
	}
	logging.Configure(false, logFilePath)
	gin.SetMode(gin.ReleaseMode)
}

// openDatabase opens the database, which applies migrations. The caller closes it.
func (s *server) openDatabase() (*sql.DB, error) {
	sqlDB, err := db.Open(s.cfg.DBFile)
	if err != nil {
		slog.Error("failed to open database", "error", err)
		return nil, errStartup
	}
	s.deps.SQLDB = sqlDB
	s.deps.Queries = db.New(sqlDB)
	s.deps.Version = config.Version
	return sqlDB, nil
}

// seed adds the default data a new database needs.
func (s *server) seed() error {
	if err := seed.Seed(context.Background(), s.deps.SQLDB); err != nil {
		slog.Error("failed to seed database", "error", err)
		return errStartup
	}
	return nil
}

// applyAdminPassword applies --admin-password, when given.
func (s *server) applyAdminPassword() error {
	if s.cfg.AdminPassword == "" {
		return nil
	}
	if err := resetAdminPassword(context.Background(), s.deps.Queries, s.cfg.AdminPassword); err != nil {
		slog.Error("admin password reset failed", "error", err)
		return errStartup
	}
	return nil
}

// resolveEncryptionKey reads the key from --encryption-key-file, when given.
func (s *server) resolveEncryptionKey() error {
	if err := s.cfg.ResolveEncryptionKey(); err != nil {
		slog.Error("failed to resolve encryption key", "error", err)
		return errStartup
	}
	s.deps.EncryptionKey = s.cfg.EncryptionKey
	return nil
}

// newForwarding builds the Downstream and Webhook services, which need the audio
// processor. They hold no resources until startForwarding starts them.
func (s *server) newForwarding() {
	s.downstream = downstream.NewService(s.deps.Queries, s.deps.Processor, s.cfg.EncryptionKey)
	s.webhooks = webhook.NewService(s.deps.Queries, s.cfg.EncryptionKey, config.Version)
}

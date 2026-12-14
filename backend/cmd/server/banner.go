package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/revtex/squelch/internal/audio"
	"github.com/revtex/squelch/internal/config"
	"github.com/revtex/squelch/internal/logging"
)

// bootSettings are the stored settings start-up reports in the banner and the start-up log.
type bootSettings struct {
	logLevel, publicAccess, autoPopulateSystems string
	whisperConfigured                           bool
}

// announce finds the optional encoders, applies the stored log level, and prints the
// banner. It runs before the noisy migration and init phase, so the banner is the first
// thing users see in the log.
func (s *server) announce() error {
	s.probeFeatures()
	s.loadBootSettings()
	printStartupBanner(s.bannerData())
	slog.Debug("server: loaded settings from db",
		"log_level", s.boot.logLevel,
		"public_access", s.boot.publicAccess,
		"auto_populate_systems", s.boot.autoPopulateSystems,
	)
	return nil
}

// probeFeatures checks for FFmpeg and, through it, the libfdk_aac encoder.
func (s *server) probeFeatures() {
	s.deps.FFmpegAvailable = audio.CheckFFmpeg()
	if s.deps.FFmpegAvailable {
		probeCtx, cancelProbe := context.WithTimeout(context.Background(), 10*time.Second)
		s.deps.FDKAACAvailable = audio.CheckLibFDKAAC(probeCtx)
		cancelProbe()
	}
}

func (s *server) loadBootSettings() {
	ctx := context.Background()
	if level, ok := s.lookupSetting(ctx, "logLevel"); ok {
		s.boot.logLevel = level
		if err := logging.SetLevel(level); err != nil {
			slog.Warn("invalid persisted log level, keeping default", "value", level, "error", err)
		}
	}
	s.boot.publicAccess = s.setting(ctx, "publicAccess")
	s.boot.autoPopulateSystems = s.setting(ctx, "autoPopulateSystems")
	s.boot.whisperConfigured = s.setting(ctx, "transcriptionEnabled") == "true"
}

// lookupSetting returns a stored setting, and whether it could be read.
func (s *server) lookupSetting(ctx context.Context, key string) (string, bool) {
	row, err := s.deps.Queries.GetSetting(ctx, key)
	if err != nil {
		return "", false
	}
	return row.Value, true
}

// setting returns a stored setting, or "" when it can't be read.
func (s *server) setting(ctx context.Context, key string) string {
	value, _ := s.lookupSetting(ctx, key)
	return value
}

func (s *server) bannerData() startupBannerData {
	cfg := s.cfg
	listenURL := cfg.Listen
	if listenURL[0] == ':' {
		listenURL = "0.0.0.0" + listenURL
	}
	scheme := "http"
	if cfg.SSLCert != "" || cfg.SSLAutoCert != "" {
		scheme = "https"
	}
	return startupBannerData{
		Version:             config.Version,
		URL:                 scheme + "://" + listenURL,
		Database:            cfg.DBFile,
		Recordings:          cfg.RecordingsDir,
		Timezone:            cfg.Timezone,
		LogLevel:            logging.GetLevel(),
		SSL:                 sslEnabled(cfg),
		EncryptionAtRest:    cfg.EncryptionKey != "",
		JWTSecretExternal:   os.Getenv("SQUELCH_JWT_SECRET") != "",
		FFmpeg:              s.deps.FFmpegAvailable,
		FDKAAC:              s.deps.FDKAACAvailable,
		Whisper:             s.boot.whisperConfigured,
		PublicAccess:        s.boot.publicAccess == "true",
		AutoPopulateSystems: s.boot.autoPopulateSystems == "true",
	}
}

// sslEnabled reports whether the server serves HTTPS: auto-cert, or a certificate and key.
func sslEnabled(cfg *config.Config) bool {
	return cfg.SSLAutoCert != "" || (cfg.SSLCert != "" && cfg.SSLKey != "")
}

// startupBannerData carries everything the human-readable startup banner shows.
type startupBannerData struct {
	Version             string
	URL                 string
	Database            string
	Recordings          string
	Timezone            string
	LogLevel            string
	SSL                 bool
	EncryptionAtRest    bool
	JWTSecretExternal   bool
	FFmpeg              bool
	FDKAAC              bool
	Whisper             bool
	PublicAccess        bool
	AutoPopulateSystems bool
}

// printStartupBanner writes a compact, human-readable startup summary to
// stdout. The same information is emitted as structured JSON via
// slog.Info("server: startup complete", ...) for log aggregation.
func printStartupBanner(d startupBannerData) {
	var b strings.Builder
	b.WriteString(bannerBox("O P E N S C A N N E R   v" + d.Version))
	for _, row := range bannerRows(d) {
		b.WriteString("  " + row[0] + row[1] + "\n")
	}
	b.WriteString("\n")
	if !d.EncryptionAtRest {
		b.WriteString(encryptionWarning)
	}
	fmt.Fprint(os.Stdout, b.String())
}

// bannerRows are the banner's dotted label and value lines.
func bannerRows(d startupBannerData) [][2]string {
	jwtSource := "in database"
	if d.JWTSecretExternal {
		jwtSource = "external (env)"
	}
	return [][2]string{
		{"URL ............... ", d.URL},
		{"Database .......... ", d.Database},
		{"Recordings ........ ", d.Recordings},
		{"Timezone .......... ", d.Timezone},
		{"Log level ......... ", d.LogLevel},
		{"TLS enabled ....... ", yesNo(d.SSL)},
		{"Encryption at rest  ", yesNo(d.EncryptionAtRest)},
		{"JWT secret ........ ", jwtSource},
		{"Public access ..... ", yesNo(d.PublicAccess)},
		{"FFmpeg ............ ", yesNo(d.FFmpeg)},
		{"libfdk_aac ........ ", yesNo(d.FDKAAC)},
		{"Transcription ..... ", yesNo(d.Whisper)},
	}
}

// bannerBox is the banner's title, centred in a box.
func bannerBox(title string) string {
	const innerWidth = 55
	border := strings.Repeat("─", innerWidth)
	pad := max((innerWidth-len(title))/2, 0)
	rightPad := max(innerWidth-pad-len(title), 0)
	headerLine := strings.Repeat(" ", pad) + title + strings.Repeat(" ", rightPad)
	return "\n  ┌" + border + "┐\n  │" + headerLine + "│\n  └" + border + "┘\n"
}

const encryptionWarning = "  ⚠ WARNING: encryption at rest is disabled — the JWT signing secret and\n" +
	"    downstream API keys are stored in plaintext in the database. Anyone\n" +
	"    with read access to the DB file can forge admin tokens.\n" +
	"    Fix: set SQUELCH_ENCRYPTION_KEY (or --encryption-key) to a 32-byte\n" +
	"    random value. See docs/deployment-guide.md#keeping-secrets-safe.\n\n"

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

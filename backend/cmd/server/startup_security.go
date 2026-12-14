package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/gin-gonic/gin"
	"github.com/revtex/squelch/internal/auth"
	"github.com/revtex/squelch/internal/db"
	"github.com/revtex/squelch/internal/geoip"
	"github.com/revtex/squelch/internal/ipblock"
	"github.com/revtex/squelch/internal/secrets"
)

// checkSecrets confirms every stored secret can be read, encrypts any still in plaintext,
// then loads the JWT signing secret. The order matters: CheckReadable runs first so that an
// unmigrated v2 database is reported as such, rather than as the "wrong key?" migrateSecrets
// would otherwise blame it on, and the JWT secret loads after migrateSecrets so a plaintext
// value gets encrypted first.
func (s *server) checkSecrets() error {
	ctx, q, key := context.Background(), s.deps.Queries, s.cfg.EncryptionKey
	if err := secrets.CheckReadable(ctx, q, key); err != nil {
		fmt.Fprintf(os.Stderr, "\nsquelch: %v\n\n", err)
		return errStartup
	}
	if err := migrateSecrets(ctx, q, s.deps.SQLDB, key); err != nil {
		slog.Error("secrets encryption migration failed", "error", err)
		return errStartup
	}
	if err := auth.InitJWTSecret(ctx, &jwtSecretStore{q: q}, key); err != nil {
		slog.Error("failed to initialise JWT secret", "error", err)
		return errStartup
	}
	return nil
}

// loadIPBlocks loads the address blocks before the server listens, so they apply from the
// first request after a restart. A database that can't be read here is fatal, rather than
// silently serving every blocked address. The optional country lookup opens after it.
func (s *server) loadIPBlocks() error {
	cfg := s.cfg
	trustedAddrs, err := cfg.TrustedAddressList()
	if err != nil {
		slog.Error("invalid trusted addresses", "value", cfg.TrustedAddresses, "error", err)
		return errStartup
	}
	if len(trustedAddrs) > 0 && cfg.ProxiesAreDefault() {
		slog.Warn("trusted addresses are set but trusted proxies are still the default: " +
			"any client on a private network can claim a trusted address. Set --trusted-proxies to your reverse proxy's address")
	}
	s.deps.IPBlocks = ipblock.New(trustedAddrs)
	if err := s.deps.IPBlocks.Reload(context.Background(), s.deps.Queries); err != nil {
		slog.Error("failed to load ip blocks", "error", err)
		return errStartup
	}
	s.openGeoIP()
	return nil
}

// openGeoIP opens the country lookup for the admin's connection list, from a file the
// operator supplies. It is optional: a missing or unreadable file only turns the country
// column off.
func (s *server) openGeoIP() {
	path := s.cfg.GeoIPDB
	if path == "" {
		return
	}
	d, err := geoip.Open(path)
	if err != nil {
		slog.Warn("geoip: country lookup is off: the database could not be opened", "path", path, "error", err)
		return
	}
	s.geoDB = d
	slog.Info("geoip: country lookup is on", "path", path, "type", d.Type())
}

// buildRouter creates the Gin router. Routes are registered once the services are running.
func (s *server) buildRouter() error {
	router := gin.New()
	// Multipart parts beyond this are spooled to temp files rather than held
	// in memory. Legacy uploads may carry the API key as a form field, so the
	// form is parsed before the key is checked; a small threshold keeps an
	// unauthenticated body from costing more than a few MiB of heap. Request
	// size itself is capped per route by MaxBodySize.
	router.MaxMultipartMemory = 8 << 20
	// Only honour X-Forwarded-For from configured proxies, so a direct client
	// cannot pick the IP that login lockout and rate limits are keyed on.
	if err := router.SetTrustedProxies(s.cfg.TrustedProxyList()); err != nil {
		slog.Error("invalid trusted proxies", "value", s.cfg.TrustedProxies, "error", err)
		return errStartup
	}
	router.Use(gin.Recovery())
	s.router = router
	return nil
}

// jwtSecretStore adapts *db.Queries to the auth.InitJWTSecret loader interface.
type jwtSecretStore struct{ q *db.Queries }

func (s *jwtSecretStore) Get(ctx context.Context, key string) (string, error) {
	row, err := s.q.GetSetting(ctx, key)
	if err != nil {
		return "", err
	}
	return row.Value, nil
}

func (s *jwtSecretStore) Upsert(ctx context.Context, key, value string) error {
	return s.q.UpsertSetting(ctx, db.UpsertSettingParams{Key: key, Value: value})
}

package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/revtex/squelch/internal/config"
	"github.com/revtex/squelch/internal/logging"
	"golang.org/x/crypto/acme/autocert"
)

// serve starts the HTTP server, and the TLS server when one is configured, and blocks until
// the run is stopped or a server fails. It returns the servers for shutdown (tlsSrv may be
// nil) and the server error, if that is what ended it.
func (s *server) serve(ctx context.Context, stop context.CancelFunc) (srv, tlsSrv *http.Server, err error) {
	// Fatal server errors, from either server, end the run.
	serverErr := make(chan error, 2)
	srv = s.startHTTPServer(serverErr)
	tlsSrv = s.startTLS(srv, serverErr)
	s.logStartupComplete()

	select {
	case <-ctx.Done():
		slog.Info("shutting down server...")
	case err = <-serverErr:
		slog.Error("server error", "error", err)
		stop()
	}
	return srv, tlsSrv, err
}

// newHTTPServer is an HTTP server with Squelch's timeouts.
func newHTTPServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
}

// listenInBackground runs listen in a goroutine and reports any error but a clean close.
func listenInBackground(listen func() error, errCh chan<- error) {
	go func() {
		if err := listen(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()
}

// startHTTPServer serves the router over plain HTTP. When SSL is configured it serves only
// a redirect to HTTPS, so plaintext application traffic is never served to clients.
func (s *server) startHTTPServer(errCh chan<- error) *http.Server {
	var handler http.Handler = s.router
	if sslEnabled(s.cfg) {
		tlsAddr := s.tlsAddr()
		handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// G710: the plain-HTTP to HTTPS bounce; the Host header only redirects the sender's own request.
			http.Redirect(w, r, httpsURL(r.Host, tlsAddr, r.RequestURI), http.StatusMovedPermanently) //nolint:gosec // G710: see above
		})
	}
	srv := newHTTPServer(s.cfg.Listen, handler)
	listenInBackground(func() error {
		slog.Info("HTTP server listening", "addr", srv.Addr)
		return srv.ListenAndServe()
	}, errCh)
	return srv
}

// httpsURL is where a plain-HTTP request for uri on host goes: the same host name, on the HTTPS
// server's port, which the URL leaves out when it is 443.
func httpsURL(host, tlsAddr, uri string) string {
	name, _, err := net.SplitHostPort(host)
	if err != nil {
		name = strings.Trim(host, "[]") // no port in the Host header
	}
	_, port, err := net.SplitHostPort(tlsAddr)
	if err != nil || port == "443" || port == "" {
		if strings.Contains(name, ":") {
			name = "[" + name + "]"
		}
		return "https://" + name + uri
	}
	return "https://" + net.JoinHostPort(name, port) + uri
}

// startTLS starts the HTTPS server: with Let's Encrypt when auto-cert is set, or with the
// configured certificate and key. It returns nil when neither is configured.
func (s *server) startTLS(httpSrv *http.Server, errCh chan<- error) *http.Server {
	switch {
	case s.cfg.SSLAutoCert != "":
		return s.startAutoCertServer(httpSrv, errCh)
	case s.cfg.SSLCert != "" && s.cfg.SSLKey != "":
		return s.startTLSServer(errCh)
	}
	return nil
}

// tlsAddr is the HTTPS listen address, :443 by default.
func (s *server) tlsAddr() string {
	if s.cfg.SSLListen == "" {
		return ":443"
	}
	return s.cfg.SSLListen
}

// startTLSServer starts an HTTPS server with the provided certificate and key files.
func (s *server) startTLSServer(errCh chan<- error) *http.Server {
	cfg := s.cfg
	srv := newHTTPServer(s.tlsAddr(), s.router)
	listenInBackground(func() error {
		slog.Info("TLS server listening", "addr", srv.Addr, "cert", cfg.SSLCert)
		return srv.ListenAndServeTLS(cfg.SSLCert, cfg.SSLKey)
	}, errCh)
	return srv
}

// startAutoCertServer starts an HTTPS server with Let's Encrypt auto-certificate management.
// httpSrv is the already-started HTTP server whose handler is augmented with the
// ACME HTTP-01 challenge responder for certificate issuance without ALPN.
func (s *server) startAutoCertServer(httpSrv *http.Server, errCh chan<- error) *http.Server {
	m := &autocert.Manager{
		Prompt:     autocert.AcceptTOS,
		HostPolicy: autocert.HostWhitelist(s.cfg.SSLAutoCert),
		Cache:      autocert.DirCache(config.TestPath("autocert-cache", "autocert-cache")),
	}
	// The existing redirect handler is preserved for non-challenge requests.
	httpSrv.Handler = m.HTTPHandler(httpSrv.Handler)
	srv := newHTTPServer(s.tlsAddr(), s.router)
	srv.TLSConfig = m.TLSConfig()
	listenInBackground(func() error {
		slog.Info("TLS server listening (auto-cert)", "addr", srv.Addr, "domain", s.cfg.SSLAutoCert)
		return srv.ListenAndServeTLS("", "")
	}, errCh)
	return srv
}

func (s *server) logStartupComplete() {
	cfg := s.cfg
	slog.Info("server: startup complete",
		"version", config.Version,
		"addr", cfg.Listen,
		"ssl_enabled", sslEnabled(cfg),
		"db", cfg.DBFile,
		"recordings_dir", cfg.RecordingsDir,
		"log_level", logging.GetLevel(),
		"timezone", cfg.Timezone,
		"encryption_key_loaded", cfg.EncryptionKey != "",
		"ffmpeg_available", s.deps.FFmpegAvailable,
		"fdk_aac_available", s.deps.FDKAACAvailable,
		"whisper_available", s.deps.WhisperAvailable,
		"public_access", s.boot.publicAccess == "true",
		"auto_populate_systems", s.boot.autoPopulateSystems == "true",
	)
}

// shutdown gives the servers ten seconds to finish their requests, then stops the services
// that hold connections open.
func (s *server) shutdown(srv, tlsSrv *http.Server) {
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("HTTP server shutdown error", "error", err)
	}
	if tlsSrv != nil {
		if err := tlsSrv.Shutdown(shutdownCtx); err != nil {
			slog.Error("TLS server shutdown error", "error", err)
		}
	}
	s.downstream.Stop()
	s.deps.TRMqttManager.Stop()
	_ = s.geoDB.Close()
	slog.Info("server: shutdown complete")
}

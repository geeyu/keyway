package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/geeyu/keyway/internal/domain"
	"github.com/geeyu/keyway/internal/httpserver"
	"github.com/geeyu/keyway/internal/storage"
)

func envOrDefault(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func envIntOrDefault(key string, def int) int {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func runServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	dataDir := fs.String("data-dir", defaultDataDir(), "Data directory storing keyway.db and optional tls/")
	host := fs.String("host", envOrDefault("KEYWAY_HOST", domain.DefaultHost), "Listen address")
	port := fs.Int("port", envIntOrDefault("KEYWAY_PORT", domain.DefaultPort), "Listen port (1-65535)")
	title := fs.String("title", envOrDefault("KEYWAY_TITLE", ""), "Runtime override for site title (empty = use SQLite setting)")
	publicOrigin := fs.String("public-origin", envOrDefault("KEYWAY_PUBLIC_ORIGIN", ""), "Runtime override for single public origin, e.g. https://gw.example.com")
	trustedProxy := fs.String("trusted-proxy", envOrDefault("KEYWAY_TRUSTED_PROXY", ""), "Runtime override for trusted reverse-proxy CIDR, e.g. 127.0.0.1/32")
	tlsCert := fs.String("tls-cert", envOrDefault("KEYWAY_TLS_CERT", ""), "TLS certificate PEM path")
	tlsKey := fs.String("tls-key", envOrDefault("KEYWAY_TLS_KEY", ""), "TLS private key PEM path")
	tlsSelfSigned := fs.Bool("tls-selfsigned", false, "Generate/use a self-signed certificate under <data-dir>/tls/")

	if err := fs.Parse(args); err != nil {
		return err
	}

	if *port < 1 || *port > 65535 {
		return fmt.Errorf("invalid --port %d (must be 1-65535)", *port)
	}
	if (*tlsCert != "") != (*tlsKey != "") {
		return fmt.Errorf("TLS requires both --tls-cert and --tls-key")
	}

	normOrigin, err := domain.ValidatePublicOrigin(*publicOrigin)
	if err != nil {
		return err
	}
	normTrusted, err := domain.ValidateTrustedProxy(*trustedProxy)
	if err != nil {
		return err
	}

	certPath, keyPath := *tlsCert, *tlsKey
	if *tlsSelfSigned {
		certPath, keyPath, err = ensureSelfSignedCert(filepath.Join(*dataDir, "tls"))
		if err != nil {
			return fmt.Errorf("self-signed TLS: %w", err)
		}
	}
	tlsEnabled := certPath != "" && keyPath != ""
	if tlsEnabled {
		if _, err := os.Stat(certPath); err != nil {
			return fmt.Errorf("tls cert %s: %w", certPath, err)
		}
		if _, err := os.Stat(keyPath); err != nil {
			return fmt.Errorf("tls key %s: %w", keyPath, err)
		}
	}

	st, err := storage.Open(*dataDir)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer func() {
		if cerr := st.Close(); cerr != nil {
			log.Printf("close sqlite: %v", cerr)
		}
	}()

	srv, err := httpserver.New(st, httpserver.Options{
		ListenPort:      *port,
		Version:         version,
		TitleOverride:   strings.TrimSpace(*title),
		OriginOverride:  normOrigin,
		TrustedOverride: normTrusted,
	})
	if err != nil {
		return fmt.Errorf("init server: %w", err)
	}
	defer srv.Close()

	addr := net.JoinHostPort(*host, strconv.Itoa(*port))
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", addr, err)
	}

	httpServer := &http.Server{
		Addr:              addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	bgCtx, bgCancel := context.WithCancel(context.Background())
	defer bgCancel()
	srv.StartBackground(bgCtx)

	// Signal handling: SIGINT/SIGTERM for graceful shutdown, SIGHUP for live reload.
	sigCh := make(chan os.Signal, 2)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(sigCh)
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		for sig := range sigCh {
			if sig == syscall.SIGHUP {
				if err := srv.Reload(); err != nil {
					log.Printf("SIGHUP reload failed: %v", err)
				} else {
					log.Printf("SIGHUP reloaded state (%d service(s))", len(srv.Snapshot().Services))
				}
				continue
			}
			log.Printf("received %s, shutting down gracefully", sig)
			bgCancel()
			srv.ShutdownSubsystems()
			shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			if err := httpServer.Shutdown(shutCtx); err != nil {
				log.Printf("graceful shutdown error: %v; forcing close", err)
				_ = httpServer.Close()
			}
			cancel()
			return
		}
	}()

	snap := srv.Snapshot()
	scheme := "http"
	if tlsEnabled {
		scheme = "https"
	}
	log.Printf("Keyway %s listening on %s://%s", version, scheme, addr)
	log.Printf("database: %s (%d service(s))", st.Path(), len(snap.Services))
	if snap.Owner == nil {
		log.Printf("first-run setup required: open %s://%s/_/auth/setup or run `keyway init`", scheme, addr)
	}
	if snap.Settings.TrustedProxy != "" {
		if domain.IsTrustedProxyTooBroad(snap.Settings.TrustedProxy) {
			log.Printf("WARNING: trusted_proxy %q covers the whole address space; X-Forwarded-* can be spoofed", snap.Settings.TrustedProxy)
		}
		log.Printf("trusted proxy: %s", snap.Settings.TrustedProxy)
	}
	if snap.Settings.PublicOrigin != "" {
		log.Printf("public origin: %s", snap.Settings.PublicOrigin)
	}

	var serveErr error
	if tlsEnabled {
		serveErr = httpServer.ServeTLS(ln, certPath, keyPath)
	} else {
		serveErr = httpServer.Serve(ln)
	}
	if serveErr != nil && serveErr != http.ErrServerClosed {
		return serveErr
	}
	// Wait for httpServer.Shutdown to finish draining in-flight HTTP handlers
	// before defer srv.Close() and defer st.Close() run.
	if serveErr == http.ErrServerClosed {
		<-shutdownDone
	}
	return nil
}

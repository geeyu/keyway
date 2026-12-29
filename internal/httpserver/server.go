package httpserver

import (
	"context"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/geeyu/keyway/internal/auth"
	"github.com/geeyu/keyway/internal/domain"
	"github.com/geeyu/keyway/internal/health"
	"github.com/geeyu/keyway/internal/proxy"
	"github.com/geeyu/keyway/internal/push"
	"github.com/geeyu/keyway/internal/router"
	"github.com/geeyu/keyway/internal/stats"
	"github.com/geeyu/keyway/internal/storage"
	"github.com/geeyu/keyway/internal/web"
)

const (
	pendingTTLSeconds = 300
	setupTTLSeconds   = 600
)

// Options configures runtime overrides for Server (none mutate SQLite).
type Options struct {
	ListenPort      int
	Version         string
	TitleOverride   string
	OriginOverride  string
	TrustedOverride string
	UpdateCheckURL  string
}

// Server wires storage, auth, lock-free router, proxy engine, health prober,
// runtime stats, and embedded web renderer.
type Server struct {
	store        *storage.Store
	auth         *auth.Authenticator
	router       *router.Router
	proxy        *proxy.Engine
	health       *health.Prober
	stats        *stats.Collector
	web          *web.Renderer
	push         *push.Sender
	sse          *sseHub
	sessTrack    *sessionTracker
	pkStore      *passkeyChallengeStore
	loginLimiter *auth.RateLimiter
	totpLimiter  *auth.RateLimiter
	shareLimiter *auth.RateLimiter
	opts         Options

	bgMu     sync.Mutex
	bgClosed bool
	bgCtx    context.Context
	bgCancel context.CancelFunc
	bgWG     sync.WaitGroup
}

// New constructs and initializes a Server from an opened SQLite store.
func New(store *storage.Store, opts Options) (*Server, error) {
	renderer, err := web.New()
	if err != nil {
		return nil, err
	}

	settings, err := store.GetSettings()
	if err != nil {
		return nil, err
	}
	settings = applyRuntimeOverrides(settings, opts)

	collector := stats.New()
	dialer := proxy.NewSafeDialer(opts.ListenPort)
	engine := proxy.NewEngine(dialer, collector)
	prober := health.NewProber(dialer)
	authenticator := auth.New(settings.SessionSecret, settings.SessionTTL, settings.TrustedProxy)

	bgCtx, bgCancel := context.WithCancel(context.Background())
	s := &Server{
		store:        store,
		auth:         authenticator,
		router:       router.New(),
		proxy:        engine,
		health:       prober,
		stats:        collector,
		web:          renderer,
		push:         push.NewSender(store),
		sse:          newSSEHub(),
		sessTrack:    newSessionTracker(),
		pkStore:      newPasskeyChallengeStore(),
		loginLimiter: auth.NewRateLimiter(10, 15*time.Minute),
		totpLimiter:  auth.NewRateLimiter(10, 15*time.Minute),
		shareLimiter: auth.NewRateLimiter(10, 15*time.Minute),
		opts:         opts,
		bgCtx:        bgCtx,
		bgCancel:     bgCancel,
	}
	prober.SetOnUpdate(func(h map[string]domain.HealthState) {
		s.sse.broadcast("health", map[string]any{
			"health": h,
			"stats":  s.stats.Snapshot(),
		})
	})
	prober.SetOnTransition(func(t health.Transition) {
		if !s.router.Snapshot().Settings.PushHealthAlerts {
			return
		}
		targetURL := domain.SystemPrefix + "/"
		if t.ServicePath != "" {
			targetURL = domain.SystemPrefix + "/app" + t.ServicePath
		}
		if t.To == "down" {
			detail := "后端服务探测不可达，请检查宿主机或端口状态。"
			if t.Error != "" {
				detail = "探测异常：" + t.Error
			}
			s.sendPushAsync(domain.PushPayload{
				Title: "⚠️ " + t.ServiceName + " 已离线",
				Body:  detail,
				URL:   targetURL,
				Tag:   "health-" + t.ServiceID,
			})
		} else if t.To == "up" {
			s.sendPushAsync(domain.PushPayload{
				Title: "✅ " + t.ServiceName + " 已恢复在线",
				Body:  "后端健康检查恢复正常，点击即可打开应用。",
				URL:   targetURL,
				Tag:   "health-" + t.ServiceID,
			})
		}
	})
	if err := s.Reload(); err != nil {
		return nil, err
	}
	return s, nil
}

func applyRuntimeOverrides(st domain.Settings, opts Options) domain.Settings {
	if opts.TitleOverride != "" {
		st.SiteTitle = opts.TitleOverride
	}
	if opts.OriginOverride != "" {
		st.PublicOrigin = opts.OriginOverride
	}
	if opts.TrustedOverride != "" {
		st.TrustedProxy = opts.TrustedOverride
	}
	return st
}

// Reload loads owner, settings, and services from SQLite and atomically swaps
// the compiled routing snapshot.
func (s *Server) Reload() error {
	owner, err := s.store.GetOwner()
	if err != nil {
		return err
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		return err
	}
	settings = applyRuntimeOverrides(settings, s.opts)

	services, err := s.store.ListServices()
	if err != nil {
		return err
	}
	dv, _ := s.store.DataVersion()

	s.auth.UpdateConfig(settings.SessionTTL, settings.TrustedProxy)
	s.router.Replace(owner, settings, services, dv)

	activeIDs := make(map[string]bool, len(services))
	for _, svc := range services {
		activeIDs[svc.ID] = true
	}
	s.proxy.PruneServices(activeIDs)
	s.health.PruneIcons(activeIDs)
	s.sessTrack.clear()
	return nil
}

// goBg launches a lifecycle-tracked background goroutine tied to Server's shutdown context.
// Once ShutdownSubsystems / Close begins, new tasks are silently skipped so nothing touches
// SQLite after store.Close().
func (s *Server) goBg(fn func(ctx context.Context)) {
	s.bgMu.Lock()
	if s.bgClosed {
		s.bgMu.Unlock()
		return
	}
	ctx := s.bgCtx
	s.bgWG.Add(1)
	s.bgMu.Unlock()

	go func() {
		defer s.bgWG.Done()
		fn(ctx)
	}()
}

// triggerProbeAsync runs a single bounded background health probe snapshot.
func (s *Server) triggerProbeAsync() {
	s.goBg(func(ctx context.Context) {
		snap := s.router.Snapshot()
		if len(snap.Services) == 0 {
			return
		}
		pctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		s.health.ProbeAll(pctx, snap.Services)
	})
}

// StartBackground runs:
//  1. lightweight SQLite PRAGMA data_version polling (2s) so CLI changes hot-sync live;
//  2. periodic backend health probing (30s, plus an initial probe);
//  3. low-priority hourly SQLite maintenance (stale sessions/shares + PRAGMA optimize).
//
// Stop it by cancelling ctx or calling ShutdownSubsystems().
func (s *Server) StartBackground(ctx context.Context) {
	// Initial health probe.
	s.goBg(func(bgCtx context.Context) {
		runCtx, cancel := mergeCancel(ctx, bgCtx)
		defer cancel()
		snap := s.router.Snapshot()
		if len(snap.Services) > 0 {
			s.health.ProbeAll(runCtx, snap.Services)
		}
	})

	s.goBg(func(bgCtx context.Context) {
		runCtx, cancel := mergeCancel(ctx, bgCtx)
		defer cancel()
		syncTicker := time.NewTicker(2 * time.Second)
		healthTicker := time.NewTicker(30 * time.Second)
		maintTicker := time.NewTicker(1 * time.Hour)
		defer syncTicker.Stop()
		defer healthTicker.Stop()
		defer maintTicker.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case <-syncTicker.C:
				dv, err := s.store.DataVersion()
				if err == nil && dv != s.router.Snapshot().DataVersion {
					if rerr := s.Reload(); rerr != nil {
						log.Printf("hot reload failed: %v", rerr)
					} else {
						log.Printf("reloaded state from sqlite (data_version=%d)", dv)
						s.triggerProbeAsync()
					}
				}
			case <-healthTicker.C:
				snap := s.router.Snapshot()
				if len(snap.Services) > 0 {
					s.health.ProbeAll(runCtx, snap.Services)
				}
			case <-maintTicker.C:
				s.store.RunMaintenance()
			}
		}
	})
}

// mergeCancel derives a child context cancelled when either a or b completes.
func mergeCancel(a, b context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(a)
	stop := context.AfterFunc(b, cancel)
	return ctx, func() {
		stop()
		cancel()
	}
}

// ShutdownSubsystems closes active SSE streams and cancels background tasks BEFORE
// http.Server.Shutdown so long-lived SSE connections never stall graceful restarts.
func (s *Server) ShutdownSubsystems() {
	s.bgMu.Lock()
	s.bgClosed = true
	cancel := s.bgCancel
	s.bgMu.Unlock()
	if cancel != nil {
		cancel()
	}
	s.sse.closeAll()
}

// Close shuts down subsystems, waits for tracked background goroutines to exit,
// and releases idle proxy connections. Caller closes the store afterward.
func (s *Server) Close() {
	s.ShutdownSubsystems()
	s.bgWG.Wait()
	s.proxy.Close()
}

// Snapshot exposes the current immutable router snapshot (primarily for startup logs/tests).
func (s *Server) Snapshot() *router.Snapshot { return s.router.Snapshot() }

// Handler builds the root http.Handler with panic recovery and route dispatch.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// System control plane — ALL gateway endpoints live strictly under /_/*
	mux.HandleFunc(domain.SystemPrefix+"/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"version": s.opts.Version,
		})
	})

	// Static versioned embedded UI assets, Vite React SPA chunks & app icons.
	mux.Handle(domain.SystemPrefix+"/assets/", s.web.AssetHandler())
	mux.Handle(domain.SystemPrefix+"/dist/", s.web.DistHandler())
	iconETag := `"` + s.web.AssetVersion() + `"`
	mux.HandleFunc(domain.SystemPrefix+"/icon-192.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("ETag", iconETag)
		w.Header().Set("Cache-Control", "public, max-age=300")
		_, _ = w.Write(s.web.IconPNG(192))
	})
	mux.HandleFunc(domain.SystemPrefix+"/icon-512.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("ETag", iconETag)
		w.Header().Set("Cache-Control", "public, max-age=300")
		_, _ = w.Write(s.web.IconPNG(512))
	})

	// Web-standard root files required by browsers & iOS PWA.
	serveAppleTouch := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("ETag", iconETag)
		w.Header().Set("Cache-Control", "public, max-age=300")
		_, _ = w.Write(s.web.AppleTouchIconPNG())
	}
	mux.HandleFunc("/apple-touch-icon.png", serveAppleTouch)
	mux.HandleFunc("/apple-touch-icon-precomposed.png", serveAppleTouch)
	mux.HandleFunc("/manifest.webmanifest", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/manifest+json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(s.web.ManifestJSON(s.router.Snapshot().Settings.SiteTitle))
	})
	mux.HandleFunc("/sw.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Service-Worker-Allowed", "/")
		_, _ = w.Write(s.web.ServiceWorkerJS())
	})
	mux.HandleFunc("/favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("ETag", iconETag)
		w.Header().Set("Cache-Control", "public, max-age=3600")
		_, _ = w.Write(s.web.FaviconPNG())
	})

	// System auth flows: /_/auth/*
	mux.HandleFunc(domain.SystemPrefix+"/auth/setup", s.handleSetup)
	mux.HandleFunc(domain.SystemPrefix+"/auth/login", s.handleLoginRoute)
	mux.HandleFunc(domain.SystemPrefix+"/auth/2fa", s.handleTwoFA)
	mux.HandleFunc(domain.SystemPrefix+"/auth/passkey/begin", s.handlePasskeyLoginBegin)
	mux.HandleFunc(domain.SystemPrefix+"/auth/passkey/finish", s.handlePasskeyLoginFinish)
	mux.HandleFunc(domain.SystemPrefix+"/auth/2fa/setup", s.handleTwoFASetup)
	mux.HandleFunc(domain.SystemPrefix+"/auth/2fa/qr", s.handleTwoFAQr)
	mux.HandleFunc(domain.SystemPrefix+"/auth/logout", s.handleLogout)
	mux.HandleFunc(domain.SystemPrefix+"/auth/share-unlock", s.handleShareUnlock)

	// Per-service standalone PWA App Shell, manifest & icons: /_/app/<slug>[/manifest.webmanifest|/icon-*.png]
	mux.HandleFunc(domain.SystemPrefix+"/app/", s.handleAppShell)

	// Gateway REST API & SSE endpoints: /_/api/* (completely isolated from proxied backend /api/*)
	mux.HandleFunc(domain.SystemPrefix+"/api/events", s.requireAPI(s.handleAPIEvents))
	mux.HandleFunc(domain.SystemPrefix+"/api/services", s.requireAPI(s.handleAPIServices))
	mux.HandleFunc(domain.SystemPrefix+"/api/services/layout", s.requireAPI(s.handleAPIServicesLayout))
	mux.HandleFunc(domain.SystemPrefix+"/api/services/test", s.requireAPI(s.handleAPIServicesTest))
	mux.HandleFunc(domain.SystemPrefix+"/api/services/", s.handleAPIServicesSub)
	mux.HandleFunc(domain.SystemPrefix+"/api/health", s.requireAPI(s.handleAPIHealth))
	mux.HandleFunc(domain.SystemPrefix+"/api/stats", s.requireAPI(s.handleAPIStats))
	mux.HandleFunc(domain.SystemPrefix+"/api/audit", s.requireAPI(s.handleAPIAudit))
	mux.HandleFunc(domain.SystemPrefix+"/api/settings", s.requireAPI(s.handleAPISettings))
	mux.HandleFunc(domain.SystemPrefix+"/api/tokens", s.requireAPI(s.handleAPITokens))
	mux.HandleFunc(domain.SystemPrefix+"/api/tokens/", s.requireAPI(s.handleAPITokenByID))
	mux.HandleFunc(domain.SystemPrefix+"/api/shares", s.requireAPI(s.handleAPIShares))
	mux.HandleFunc(domain.SystemPrefix+"/api/shares/clean", s.requireAPI(s.handleAPISharesClean))
	mux.HandleFunc(domain.SystemPrefix+"/api/shares/", s.requireAPI(s.handleAPIShareByID))
	mux.HandleFunc(domain.SystemPrefix+"/api/sessions", s.requireAPI(s.handleAPISessions))
	mux.HandleFunc(domain.SystemPrefix+"/api/sessions/", s.requireAPI(s.handleAPISessionByID))
	mux.HandleFunc(domain.SystemPrefix+"/api/passkeys", s.requireAPI(s.handleAPIPasskeys))
	mux.HandleFunc(domain.SystemPrefix+"/api/passkeys/begin", s.requireAPI(s.handleAPIPasskeyBegin))
	mux.HandleFunc(domain.SystemPrefix+"/api/passkeys/finish", s.requireAPI(s.handleAPIPasskeyFinish))
	mux.HandleFunc(domain.SystemPrefix+"/api/passkeys/", s.requireAPI(s.handleAPIPasskeyByID))
	mux.HandleFunc(domain.SystemPrefix+"/api/backup/stats", s.requireAPI(s.handleAPIBackupStats))
	mux.HandleFunc(domain.SystemPrefix+"/api/backup/config", s.requireAPI(s.handleAPIBackupConfig))
	mux.HandleFunc(domain.SystemPrefix+"/api/backup/db", s.requireAPI(s.handleAPIBackupDB))
	mux.HandleFunc(domain.SystemPrefix+"/api/system/ports", s.requireAPI(s.handleAPISystemPorts))
	mux.HandleFunc(domain.SystemPrefix+"/api/system/qr", s.requireAPI(s.handleSystemQR))
	mux.HandleFunc(domain.SystemPrefix+"/api/system/update-check", s.requireAPI(s.handleSystemUpdateCheck))
	mux.HandleFunc(domain.SystemPrefix+"/api/push/config", s.requireAPI(s.handleAPIPushConfig))
	mux.HandleFunc(domain.SystemPrefix+"/api/push/subscribe", s.requireAPI(s.handleAPIPushSubscribe))
	mux.HandleFunc(domain.SystemPrefix+"/api/push/subscriptions/", s.requireAPI(s.handleAPIPushSubscriptionByID))
	mux.HandleFunc(domain.SystemPrefix+"/api/push/test", s.requireAPI(s.handleAPIPushTest))
	mux.HandleFunc(domain.SystemPrefix+"/api/push/notify", s.handleAPIPushNotify)
	mux.HandleFunc(domain.SystemPrefix+"/api/account/password", s.requireAPI(s.handleAPIAccountPassword))
	mux.HandleFunc(domain.SystemPrefix+"/api/account/revoke-sessions", s.requireAPI(s.handleAPIRevokeSessions))

	// Keyway System Console UI: /_/ (and /_ -> /_/)
	mux.HandleFunc(domain.SystemPrefix, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, domain.SystemPrefix+"/", http.StatusMovedPermanently)
	})
	mux.HandleFunc(domain.SystemPrefix+"/", s.handleConsole)

	// Decoupled Share data plane: /s/<key>/...
	mux.HandleFunc(domain.SharePrefix+"/", s.handleShareProxy)

	// Persistent Service proxy data plane: /p/<service-path>/...
	mux.HandleFunc(domain.ProxyPrefix+"/", s.handlePrefixProxy)

	// Root & unmatched fallback dispatch (backend /api/* flows cleanly here with zero collision).
	mux.HandleFunc("/", s.handleRootOrFallback)

	return s.withRecovery(mux)
}

func (s *Server) audit(action domain.AuditAction, target string, result domain.AuditResult, r *http.Request, detail string) {
	ip := ""
	if r != nil {
		ip = s.auth.ClientIP(r)
	}
	if err := s.store.LogAudit(domain.AuditEvent{
		Action: action,
		Target: target,
		Result: result,
		IP:     ip,
		Detail: detail,
	}); err != nil {
		log.Printf("audit write error: %v", err)
	}
}

func (s *Server) isSecure(r *http.Request) bool {
	return s.auth.IsSecureRequest(r, s.router.Snapshot().Settings.PublicOrigin)
}

func (s *Server) forwardedProto(r *http.Request) string {
	if s.isDirectLANRequest(r) {
		if r.TLS != nil {
			return "https"
		}
		return "http"
	}
	if orig := s.router.Snapshot().Settings.PublicOrigin; orig != "" {
		if u, err := url.Parse(orig); err == nil && u.Scheme != "" {
			return u.Scheme
		}
	}
	if s.isSecure(r) {
		return "https"
	}
	return "http"
}

func (s *Server) forwardedHost(r *http.Request) string {
	if s.isDirectLANRequest(r) && strings.TrimSpace(r.Host) != "" {
		return r.Host
	}
	if orig := s.router.Snapshot().Settings.PublicOrigin; orig != "" {
		if u, err := url.Parse(orig); err == nil && u.Host != "" {
			return u.Host
		}
	}
	return r.Host
}

func validNextPath(next string) bool {
	if next == "" {
		return false
	}
	if strings.ContainsAny(next, "\r\n") {
		return false
	}
	if strings.HasPrefix(next, "//") || !strings.HasPrefix(next, "/") {
		return false
	}
	return next == "/" ||
		next == domain.SystemPrefix+"/" ||
		strings.HasPrefix(next, domain.ProxyPrefix+"/") ||
		strings.HasPrefix(next, domain.SystemPrefix+"/app/") ||
		strings.HasPrefix(next, domain.SharePrefix+"/")
}

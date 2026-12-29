# AGENTS.md — Keyway Repository Conventions

Keyway is a **single-owner, self-hosted, SQLite-backed** authenticated reverse proxy gateway shipped as a single static Go binary (`CGO_ENABLED=0`) with an embedded React + Vite PWA console.

See [ARCHITECTURE.md](ARCHITECTURE.md) for the full 3-tier routing diagram, DDD bounded contexts, and SQLite v7 schema reference, and [DESIGN.md](DESIGN.md) for UI tokens and craft rules.

## Directory Layout & One-Way Dependencies

```text
cmd/keyway/            CLI entrypoint split by command domain:
                         main.go (dispatch), serve.go, tls.go, account.go (init/passwd/2fa-reset),
                         service.go, share.go + share_manage.go + share_probe.go,
                         token.go, tools.go (ports/notify), remote.go, expose.go,
                         doctor.go, daemon.go + daemon_templates.go, upgrade.go
internal/
  domain/              Pure domain models, policies & zero-I/O validation split by subdomain
                         (models.go [Service.Authorize], network.go [prefixes, ValidateHostSyntax, ValidatePassword],
                          service.go, share.go [UpstreamTarget, ValidateSettingsPatch], share_path.go, passcode.go; zero internal deps)
  version/             Canonical Semver + git-describe tag parser/comparator shared by CLI upgrade & UI update-check
  storage/             Single SQLite WAL persistence layer (sqlite.go write/read pools with _txlock=immediate,
                         migrations.go schema v7, and per-entity repos: owner/services/shares/sessions/passkeys/push/tokens/audit/settings/backup)
  auth/                Authenticator split by concern (auth.go, cookies.go, request.go, totp.go, rate.go)
  router/              Lock-free immutable routing table via atomic.Pointer[Snapshot]
  health/              Active backend health prober (prober.go) + SSRF-safe favicon cache (favicon.go)
  stats/               Lock-free runtime counters (HTTP + WebSocket/SSE, bounded __shares__ bucket)
  proxy/               Reverse proxy engine (proxy.go, dialer.go, rewrite.go, bwlimit.go)
  push/                Web Push VAPID sender & subscription manager
  sysports/            Local listening port & LAN/mesh origin discovery
  httpserver/          HTTP server, middleware & handlers split 1:1 by resource and control/data plane
                         (server.go, middleware.go, handler_setup.go, handler_auth.go, handler_passkey.go,
                          handler_sessions.go, handler_services.go, handler_shares_api.go, handler_shares_proxy.go,
                          handler_tokens.go, handler_telemetry.go, handler_settings.go, handler_push.go,
                          handler_backup.go, handler_proxy.go, handler_static.go, handler_app.go,
                          handler_sse.go, handler_web.go, handler_system.go)
  web/                 Single //go:embed entrypoint (web.go, pages.go, pwa.go, appicon.go, appicon_sdf.go)
    assets/            Auth/setup/error/App-Shell templates, tokens.css, auth.css, app_shell.css
    dist/              Compiled frontend bundle from web/ (committed for zero-Node `go build`)
web/                   React + TypeScript + Vite console source & W3C DTCG design tokens
  src/components/      UI components grouped by domain: layout/, ui/, service/, share/
  src/views/           Top-level views & keep-alive workspace (AppsView, SharesView, PulseView, LogsView, MeView, AppWorkspaceView)
  src/sheets/          Modal & drawer flows (including service-editor/ subpanels)
  src/native-apps/     Built-in native app adapters (Shipit, PM2, Reports)
  src/lib/             Pure API client, types, share helpers, escapeStack (LIFO overlay Esc), haptics, icon metadata & context store
  src/styles/          Design tokens & global CSS
skills/keyway/         Distributable AI Agent Skill + operational references
.agents/skills/keyway/ Workspace mirror of skills/keyway/SKILL.md
scripts/               install.sh (one-line installer) & check-redaction.mjs (privacy guard)
deploy/                Reference systemd & launchd templates
```

## Hard Invariants

1. **Strict One-Way Dependencies**: `cmd` → `httpserver` → (`web`, `proxy`, `router`, `health`, `stats`, `push`, `sysports`, `auth`, `storage`) → `domain`. Do not introduce package-level mutable global state or blocking DNS/SQL I/O inside pure `domain` validation functions.
2. **Single Source of Truth**: All runtime state (owner account, services, settings, passkeys, push subscriptions, shares, access tokens, audit log) lives in `<data-dir>/keyway.db` (`0600`, SQLite WAL schema v7 with `_txlock=immediate` writer + `query_only` reader pool). CLI and running daemon auto-sync via SQLite `PRAGMA data_version`.
3. **Security Invariants**:
   - Canonical 4-level access policy: all service proxy / App Shell / bare-redirect checks MUST flow through `domain.Service.Authorize(authed, directLAN, isWS)`.
   - Mandatory 2FA: `pending` tokens are strictly isolated by `purpose` (`2fa_verify` vs `2fa_enroll`) and bound to `session_version`. An enrolled account can never re-enter `2fa_enroll`; credential changes atomically revoke tracked rows in `sessions` inside the same SQLite write transaction.
   - WebSocket upgrades never bypass authentication on public edges; they require a valid session cookie, a scoped service access token (`Authorization: Bearer kw_...` or `?token=kw_...`), or direct LAN/mesh access for `lan`/`lan_only`/`public` services.
   - All gateway cookies (`kw_session`, `kw_pending`, `kw_setup`, `kw_route*`, `kw_su`, `kw_sv`) and gateway access tokens (`Authorization: Bearer kw_*`, `?token=kw_*`) are stripped before forwarding upstream.
   - Service Worker (`/sw.js`) is only registered on authenticated owner surfaces (`/_/` SPA & `/_/app/*`), never on unauthenticated guest pages (`base.html` / `/s/*` unlock/error pages), and only precaches core entry chunks.
   - Upstream hosts are restricted to loopback, RFC1918 private LAN, and RFC6598 CGNAT (`100.64.0.0/10`), validated off-lock before entering SQLite transactions and re-verified at dial time against DNS rebinding, blocking cloud metadata (`169.254.0.0/16`, `fe80::/10`) and gateway self-loops.
4. **Embedded Frontend Discipline**:
   - All static assets are embedded through `internal/web/web.go` only, with zero runtime external CDNs.
   - HTML responses send `Cache-Control: no-store`; hashed assets under `/_/assets/<hash>/*` and `/_/dist/assets/*` use immutable caching.
   - Any edit under `web/` must be followed by `cd web && pnpm typecheck && pnpm build` so `internal/web/dist/` stays in sync.
   - Styling follows the token and accessibility rules in `DESIGN.md`.
5. **Required Checks Before Commit**:
   - Run `make check` (`go vet ./...`, `go test -race -count=1 ./...`, `gofmt -l .`).
   - Run `node scripts/check-redaction.mjs` and ensure `0 hits`.

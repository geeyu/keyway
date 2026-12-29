# AGENTS.md — Keyway Repository Conventions

Keyway is a **single-owner, self-hosted, SQLite-backed** authenticated reverse proxy gateway shipped as a single static Go binary (`CGO_ENABLED=0`) with an embedded React + Vite PWA console.

## Directory Layout & One-Way Dependencies

```text
cmd/keyway/            CLI entrypoint (serve / init / passwd / 2fa-reset / service /
                       token / ports / doctor / daemon / upgrade / remote / expose / version)
internal/
  domain/              Pure domain models, validation rules, passcode generator, and sentinel errors (zero internal deps)
  version/             Canonical Semver + git-describe tag parser/comparator shared by CLI upgrade & UI update-check
  storage/             Single persistence layer (SQLite WAL read/write pool split, off-lock slow validation, migrations & backup)
  auth/                Authenticator (bcrypt, Session/Pending/Setup/Share cookies, WebAuthn Passkeys, TOTP anti-replay, rate limit, CSRF)
  router/              Lock-free immutable routing table via atomic.Pointer[Snapshot]
  health/              Active backend health prober (serialized ProbeAll, TCP/HTTP over SSRF-safe dialer, pruned favicon cache)
  stats/               Lock-free runtime counters (HTTP + WebSocket/SSE, bounded __shares__ bucket)
  proxy/               Reverse proxy engine (SSRF-safe dialer, self-loop guard, sync.Pool buffers, credential stripping, safe HTML injection)
  push/                Web Push VAPID sender & subscription manager
  sysports/            Local listening port & LAN/mesh origin discovery
  httpserver/          HTTP handlers split by domain + lifecycle-managed background goroutines & instant SSE shutdown
  web/                 Single //go:embed entrypoint serving embedded assets + Vite bundle + bounded icon PNG cache
    assets/            Auth/setup/error/App-Shell templates, tokens.css, auth.css, app_shell.css
    dist/              Compiled frontend bundle from web/ (committed for zero-Node `go build`)
web/                   React + TypeScript + Vite console source & W3C DTCG design tokens
skills/keyway/         Distributable AI Agent Skill + operational references
.agents/skills/keyway/ Workspace mirror of skills/keyway/SKILL.md
scripts/               install.sh (one-line installer) & check-redaction.mjs (privacy guard)
deploy/                Reference systemd & launchd templates
```

## Hard Invariants

1. **Strict One-Way Dependencies**: `cmd` → `httpserver` → (`web`, `proxy`, `router`, `health`, `stats`, `push`, `sysports`, `auth`, `storage`) → `domain`. Do not introduce package-level mutable global state.
2. **Single Source of Truth**: All runtime state (owner account, services, settings, passkeys, push subscriptions, shares, access tokens, audit log) lives in `<data-dir>/keyway.db` (`0600`). CLI and running daemon auto-sync via SQLite `PRAGMA data_version`.
3. **Security Invariants**:
   - Mandatory 2FA: `pending` tokens are strictly isolated by `purpose` (`2fa_verify` vs `2fa_enroll`) and bound to `session_version`. An enrolled account can never re-enter `2fa_enroll`.
   - WebSocket upgrades never bypass authentication via `no_auth`/`public` or `root_paths`; they require a valid session cookie or a scoped service access token (`Authorization: Bearer kw_...` or `?token=kw_...`).
   - All gateway cookies (`kw_session`, `kw_pending`, `kw_setup`, `kw_route*`, `kw_su`, `kw_sv`) and gateway access tokens (`Authorization: Bearer kw_*`, `?token=kw_*`) are stripped before forwarding upstream.
   - Service Worker (`/sw.js`) is only registered on authenticated owner surfaces (`/_/` SPA & `/_/app/*`), never on unauthenticated guest pages (`base.html` / `/s/*` unlock/error pages), and only precaches core entry chunks.
   - Upstream hosts are restricted to loopback, RFC1918 private LAN, and RFC6598 CGNAT (`100.64.0.0/10`), re-verified at dial time against DNS rebinding, blocking cloud metadata (`169.254.0.0/16`, `fe80::/10`) and gateway self-loops.
4. **Embedded Frontend Discipline**:
   - All static assets are embedded through `internal/web/web.go` only, with zero runtime external CDNs.
   - HTML responses send `Cache-Control: no-store`; hashed assets under `/_/assets/<hash>/*` and `/_/dist/assets/*` use immutable caching.
   - Any edit under `web/` must be followed by `cd web && pnpm typecheck && pnpm build` so `internal/web/dist/` stays in sync.
   - Styling follows the token and accessibility rules in `DESIGN.md`.
5. **Required Checks Before Commit**:
   - Run `make check` (`go vet ./...`, `go test -race -count=1 ./...`, `gofmt -l .`).
   - Run `node scripts/check-redaction.mjs` and ensure `0 hits`.

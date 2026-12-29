# Keyway Architecture & Database Design

This document is the canonical architectural reference for **Keyway** — a single-binary, single-owner, SQLite-backed authenticated reverse proxy gateway with an embedded React + Tailwind PWA console.

---

## 1. Architectural Principles

1. **Single Static Binary, Zero External Infrastructure**: All HTTP/WebSocket proxying, native static hosting, authentication (Password + mandatory TOTP 2FA + WebAuthn Passkeys), Web Push, health probing, metrics, and embedded web UI ship in one `CGO_ENABLED=0` Go binary (~20 MB). No Nginx, Redis, PostgreSQL, or runtime CDNs.
2. **Single Source of Truth (`keyway.db`)**: Every piece of durable state lives in `<data-dir>/keyway.db` (`0600`). CLI commands (`service`, `share`, `token`, `passwd`, `2fa-reset`) write directly to SQLite; the running daemon auto-syncs within 2 seconds via `PRAGMA data_version` without restarts.
3. **Strict One-Way Dependency DAG**: Pure domain rules sit at the bottom with zero internal or I/O dependencies; infrastructure adapters depend inward; zero mutable package-level globals.
4. **Restrained Simplicity (No Ceremonial Layers)**: Keyway intentionally omits redundant `Repository` mock interfaces, `UseCase` pass-through layers, and mirrored `DTO`/`Entity` structs. Pure business invariants live in `internal/domain`; atomic persistence lives in `internal/storage`; thin transport adapters live in `internal/httpserver` and `cmd/keyway`.

---

## 2. Three-Tier Isolated Routing Model

Keyway divides URL space into three non-overlapping planes so control-plane routes, mounted apps, and external shares never collide or leak cookies into each other:

| Plane | Prefix | Purpose | Auth & Cookie Boundary |
| --- | --- | --- | --- |
| **System Control Plane** | `/_/*` | Console SPA (`/_/`), Auth (`/_/auth/*`), Admin JSON API (`/_/api/*`), Per-service PWA Shells (`/_/app/<slug>`), Health (`/_/healthz`) | Owner session (`kw_session`) + Same-Origin CSRF; Access Tokens strictly denied except `POST /_/api/push/notify`. |
| **Mounted Services** | `/p/<slug>/*` | Long-lived reverse-proxied apps & native static sites (`scheme=static`) | 4-level policy via `domain.Service.Authorize`: `private` · `lan` · `lan_only` · `public`. All gateway cookies/tokens stripped before upstream. |
| **Decoupled Shares** | `/s/<key>/*` | Standalone external proxy or static hosting for any internal URL, local file/dir, port, or service subpath | Path-native proxy (no 302 leak to `/p/`); unlock/visit cookies strictly scoped to `Path=/s/<key>/`; zero owner SSO headers. |

```mermaid
flowchart LR
    Client["Client (Desktop / Mobile PWA / Guest)"] --> Entry["httpserver.Server"]
    Entry -->|"/_/*"| Sys["System Control Plane<br/>Console / Auth / Admin API / Health"]
    Entry -->|"/p/&lt;slug&gt;/*"| SvcAuth["domain.Service.Authorize<br/>(private | lan | lan_only | public)"]
    SvcAuth -->|"scheme=http/https"| Proxy["proxy.Engine + SafeDialer<br/>(Dial-time SSRF + Cookie/Token Strip)"]
    SvcAuth -->|"scheme=static"| Static["Native Read-Only Static Host"]
    Entry -->|"/s/&lt;key&gt;/*"| ShareGate["Share Gate & Policy<br/>(network × gate × lifecycle × capability)"]
    ShareGate -->|"service / upstream"| Proxy
    ShareGate -->|"static"| Static
    Sys --> Store[("SQLite WAL<br/>writeDB (1) + readDB (4)")]
    ShareGate --> Store
    Store -.->|"PRAGMA data_version<br/>2s live sync"| Router["router.Router<br/>atomic.Pointer[Snapshot]"]
```

---

## 3. Domain-Driven Design (DDD) & Package Boundaries

### Dependency Graph (Acyclic DAG)

```text
cmd/keyway ──▶ httpserver ──▶ web       ──▶ stats, domain
                   │      ├──▶ proxy     ──▶ auth, stats, domain
                   │      ├──▶ health    ──▶ proxy (SafeDialer), domain
                   │      ├──▶ push      ──▶ storage, domain
                   │      ├──▶ router    ──▶ domain
                   │      ├──▶ sysports  ──▶ domain
                   │      ├──▶ version   (zero internal deps)
                   │      ├──▶ auth      (zero internal deps)
                   │      └──▶ storage   ──▶ domain
```

### Bounded Contexts & Domain Invariants (`internal/domain`)

`internal/domain` is completely decoupled from `net/http`, `database/sql`, and `storage`. All core invariants are enforced once:

| Subdomain | Files | Key Models & Pure Invariants |
| --- | --- | --- |
| **Access Policy & Routing** | `models.go`, `service.go` | `Service`, `AccessMode`, `Service.Authorize(authed, directLAN, isWS) AccessDecision`, `PrepareNewService`, `ApplyServicePatch`, reserved prefix protection (`/_`, `/p`, `/s`), global uniqueness of `path` and `root_paths`. |
| **Decoupled Four-Axis Sharing** | `models.go`, `share.go`, `share_path.go`, `passcode.go` | `ShareLink` (`TargetType`: `service` / `upstream` / `static`), orthogonal `Network` (`public`/`lan`) × `Gate` (`open`/`secret`/`passcode`) × `Lifecycle` (permanent or TTL, `max_uses`) × `Capability` (`readonly`/`interactive`/`realtime`), `UpstreamTarget()`, `NormalizeShareTargetPath`, `SharePathAllowed`. |
| **Network & Identity Primitives** | `network.go` | Canonical prefixes (`TokenPrefix="kw_"`, `ShareKeyPrefix="kws_"`, `ShareIDPrefix="sh_"`, `PushIDPrefix="push_"`), `IsPrivateIP` (loopback + RFC1918 + RFC6598 CGNAT `100.64.0.0/10`, blocking link-local/IMDS), pure zero-I/O `ValidateHostSyntax`, `ValidatePassword`, `ValidateTokenExpireDays`, `ValidateSettingsPatch`. |

> **DNS I/O Separation**: `PrepareNewService` and `ApplyServicePatch` run pure `ValidateHostSyntax` inside transactions while blocking DNS/SSRF resolution (`ValidateHost` / `ResolveAllowedIPs`) runs strictly **off-lock before entering SQLite** and is re-verified at TCP dial time inside `proxy.SafeDialer` to defeat DNS rebinding.

---

## 4. SQLite Database Architecture (`Schema v7`)

### Concurrency & Connection Pools (`internal/storage/sqlite.go`)

Keyway uses pure-Go `modernc.org/sqlite` in **WAL mode** with strict file permissions (`0600` in a `0700` data directory) and dual connection pools:

- **Writer Pool (`db`, `MaxOpenConns=1`)**:
  `?_txlock=immediate&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(1)`
  Using `_txlock=immediate` ensures concurrent multi-process writers (running daemon + CLI commands) cleanly queue up to `busy_timeout(5000)` instead of failing immediately with `SQLITE_BUSY_SNAPSHOT` on read-then-write upgrades.
- **Reader Pool (`readDB`, `MaxOpenConns=4`, `query_only=1`)**:
  Serves concurrent proxy auth, token verification, share lookup, and audit queries without contending on write transactions.
- **Zero-Restart Multi-Process Live Sync**:
  A lightweight watcher polls `PRAGMA data_version` every 2 seconds and atomically swaps `router.Snapshot` (`atomic.Pointer[Snapshot]`) whenever CLI commands commit changes.
- **Safe Migrations & Snapshots**:
  Every schema step re-checks `PRAGMA user_version` inside a `BEGIN IMMEDIATE` transaction and snapshots `<db>.pre-v<N>.bak` (`0600`, unique temp file) via parameterized `VACUUM INTO ?` before upgrading. On-demand DB backups export inside a `0700` temporary directory (`os.MkdirTemp`) so secrets are never world-readable.

### Table & Index Inventory (9 Tables)

| Table | Primary Key & Unique Constraints | Key Indexes & Invariants |
| --- | --- | --- |
| `owner` | `id INTEGER PRIMARY KEY CHECK (id = 1)` | Singleton owner (`username`, `password_hash`, `totp_secret`, `session_version`). Credential changes & global revoke atomically bump `session_version` **and** revoke all rows in `sessions` inside the same write transaction. |
| `settings` | `key TEXT PRIMARY KEY` | Gateway settings, `session_secret`, `sso_hmac_secret`, and auto-initialized VAPID keys (`INSERT OR IGNORE` inside transaction). |
| `services` | `id TEXT PRIMARY KEY`, `path TEXT UNIQUE` | `idx_services_order(sort_order, id)`. Deleting a service atomically cascades cleanup to `access_tokens`, `share_links`, and `default_service_id`. |
| `share_links` | `id TEXT PRIMARY KEY`, `token_hash TEXT UNIQUE` | `idx_shares_service(service_id)`, `idx_shares_expires(expires_at)`, partial unique `idx_shares_slug(slug) WHERE slug != ''`. Expired or exhausted custom slugs are automatically reclaimed inside `CreateShare`. |
| `access_tokens` | `id TEXT PRIMARY KEY`, `token_hash TEXT UNIQUE` | `idx_tokens_service(service_id)`. SHA-256 hashed; service existence + insert executed atomically in one transaction. |
| `sessions` | `id TEXT PRIMARY KEY` | `idx_sessions_active(revoked_at, expires_at)`. Per-device session tracking supporting single-device revocation. |
| `passkeys` | `id TEXT PRIMARY KEY`, `credential_id TEXT UNIQUE` | FIDO2 / WebAuthn credentials (FaceID / TouchID) for passwordless login. |
| `push_subscriptions` | `id TEXT PRIMARY KEY`, `endpoint TEXT UNIQUE` | RFC 8291/8292 Web Push device endpoints; atomic `ON CONFLICT(endpoint) DO UPDATE ... RETURNING` upsert preserving `id` and `created_at`. |
| `audit_events` | `id INTEGER PRIMARY KEY AUTOINCREMENT` | `idx_audit_ts(ts DESC, id DESC)`, `idx_audit_action_ts(action, ts DESC, id DESC)`, `idx_audit_result_ts(result, ts DESC, id DESC)`. Fixed-width 9-digit nanosecond UTC timestamps (`2006-01-02T15:04:05.000000000Z`) guarantee exact lexicographical sorting; capped at 50,000 rows via periodic retention pruning. |

---

## 5. Security & Frontend Architecture Summary

- **Defense-in-Depth Proxy Boundary**:
  - `proxy.SafeDialer` resolves target hostnames at connection time, rejects non-private/link-local/metadata IPs, and blocks self-loops to the gateway port.
  - All gateway cookies (`kw_*`) and gateway access tokens (`Authorization: Bearer kw_*`, `?token=kw_*`) are stripped before forwarding upstream.
  - WebSocket upgrades never bypass auth on public edges (`Service.Authorize` + `ShareCapRealtime`).
- **Embedded Liquid Glass Web Console (`web/` → `internal/web/dist/`)**:
  - React 19 + TypeScript + Vite + Tailwind CSS v4 driven by W3C DTCG tokens (`web/tokens/*.tokens.json`; see [DESIGN.md](DESIGN.md)).
  - Domain-split contexts (`Navigation`, `Search`, `GatewayData`, `Telemetry`, `OverlayActions`, `OverlayState`), global LIFO `escapeStack` (`web/src/lib/escapeStack.ts`), accessible Focus Trap & trigger restoration in `GlassSheet` and `CommandPalette`, and structural flex-band mobile navigation (`MobileHeader` / scrollable `main` / `MobileTabBar`).
  - Zero external runtime CDNs; single `//go:embed` boundary in `internal/web/web.go`.

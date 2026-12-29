# Changelog

All notable changes to **Keyway** are documented in this file.
This project follows [Semantic Versioning](https://semver.org/).

---

## v2.0.0 (2026-12-29)

Keyway **v2.0.0** is a major architectural release introducing a strict **three-tier isolated routing architecture** (`/_/*`, `/p/<slug>/*`, `/s/<key>/*`), a **decoupled four-axis guest sharing engine**, **zero-process native static hosting**, a **Liquid Glass desktop/mobile UX overhaul**, and **SQLite WAL Schema v7 + DDD domain hardening**.

### Highlights

- **Three-Tier Isolated Routing Architecture**:
  - **System Control Plane (`/_/*`)**: All gateway UI, auth flows, admin REST/SSE APIs, per-service PWA shells, and health probes now live strictly under `/_/*` (`/_/`, `/_/auth/*`, `/_/api/*`, `/_/app/<slug>`, `/_/healthz`). Proxied apps using `/api/*` no longer collide with gateway endpoints.
  - **Mounted Services (`/p/<slug>/*`)**: Long-lived reverse-proxied services and zero-process static sites (`--static`), governed by unified 4-level access control (`private`, `lan`, `lan_only`, `public`).
  - **Decoupled Shares (`/s/<key>/*`)**: Standalone path-native proxy & static share plane with strictly scoped cookies (`Path=/s/<key>/`), zero pollution of your mounted Services list, and full HTML/JS/CSS sub-asset rewriting.
- **Decoupled Four-Axis Sharing (`keyway share` → `/s/<key>/`)**:
  - **Polymorphic targets**: Share any internal URL (`http://127.0.0.1:8899/...`), local file or directory (`./report/`), local TCP port (`:5173`), or mounted service subpath (`reports/q4/`) directly — no fake `Service` record required.
  - **4 orthogonal axes**:
    - **Network**: `--public` (default) or `--lan` (strict `403` from public origins).
    - **Gate**: `--slug <name>` readable URL, high-entropy secret (`kws_...`), or `--passcode <code|auto>` (rate-limited unlock form at `/_/auth/share-unlock`).
    - **Lifecycle**: `--ttl 15m/24h/7d/30d`, `--permanent`, `--max-uses <N>`, `--once` (burn-after-reading).
    - **Capability**: `--readonly` (default `GET`/`HEAD`/`OPTIONS`), `--writable` (interactive HTTP writes), `--realtime` (includes WebSocket upgrades).
  - **Unified CLI operations**: `keyway share <target>`, `list`, non-destructive `check` (does not consume `max_uses`), end-to-end `verify`, `revoke`, and `clean`.
- **Native Zero-Process Static Hosting (`--static`)**:
  - Serve local HTML reports, docs, or static SPA builds directly from Keyway (`scheme=static`) with safe directory traversal protection and zero external web servers.
- **Liquid Glass Console & Mobile UX Overhaul**:
  - Promoted **Shares Center** to a first-class top-level navigation tab with instant creation drawer, one-click link/passcode copy, status filters, and quick revoke/clean.
  - Refined desktop (1440px) and mobile (390px) layouts, unified `Escape` overlay stack, dialog focus traps, ≥16px inputs to prevent iOS zoom, and crisp dark/light contrast across all modals and states.
- **SQLite WAL Schema v7 & DDD Architecture Hardening**:
  - Split SQLite read/write connection pools with `_txlock=immediate`, `PRAGMA busy_timeout=5000`, and `WAL` mode; graceful shutdown drains SSE streams and background goroutines cleanly in milliseconds.
  - Schema **v6** upgrades `share_links` into the polymorphic four-axis model with automatic slug reclamation on revoke/cleanup; Schema **v7** normalizes `audit_events.ts` to fixed-width 9-digit UTC nanoseconds with composite `(action, ts DESC, id DESC)` and `(result, ts DESC, id DESC)` indexes.
  - Consolidated single-point domain authorization (`Service.Authorize`), pure host/CIDR validation (multi-CIDR `trusted_proxy`), atomic session revocation on password/2FA changes, and dial-time SSRF/DNS-rebinding defense.
  - Added [ARCHITECTURE.md](ARCHITECTURE.md), updated [AGENTS.md](AGENTS.md), and refreshed bundled deployment templates & AI Agent Skill (`skills/keyway/`).

---

## Upgrading from v1.2.x to v2.0.0

> **CRITICAL — Read Before Running `keyway upgrade` on v1.2.x**
>
> In **v1.2.x**, plain `keyway upgrade` restarts the daemon and verifies `http://127.0.0.1:<port>/healthz`. Because **v2.0.0** moved the health endpoint to **`/_/healthz`**, running plain `keyway upgrade` directly from a v1.2.x binary will see HTTP `404` on `/healthz` and **automatically roll back to v1.2.x**.
>
> Use one of the verified zero-fail commands below to cross from `v1.2.x` to `v2.0.0`. Once on `v2.0.0`, all future `v2.x` upgrades work normally with plain `keyway upgrade`.

### Step 1 — Upgrade the Binary & Restart Daemon

Choose the method matching your installation:

#### Option A: In-Place Self-Upgrade on the Gateway Server (Recommended)

```bash
keyway upgrade --no-restart && keyway daemon restart
```

*Why this works cleanly*: `v1.2.x` creates a pre-upgrade SQLite backup, verifies `SHA256SUMS.txt`, atomically swaps in the `v2.0.0` binary, and skips its legacy `/healthz` probe. The newly installed `v2.0.0` binary then runs `keyway daemon restart` and verifies `http://127.0.0.1:<port>/_/healthz`.

#### Option B: One-Line Installer Script (Linux / macOS)

```bash
curl -fsSL https://raw.githubusercontent.com/geeyu/keyway/main/scripts/install.sh | bash
keyway daemon restart
```

#### Option C: Remote Upgrade from Your Laptop (`keyway remote`)

```bash
# 1. Swap remote gateway binary without legacy /healthz rollback, then restart with v2.0.0
keyway remote upgrade --no-restart
ssh <gateway-host> '~/.local/bin/keyway daemon restart'

# 2. Upgrade your laptop's local keyway binary (no daemon installed -> plain upgrade works)
keyway upgrade
```

#### Option D: Docker Compose

```bash
cd /path/to/keyway
git pull --ff-only
docker compose build --pull
docker compose up -d
```

The updated [Dockerfile](Dockerfile) automatically switches container `HEALTHCHECK` from `/healthz` to `/_/healthz`.

---

### Step 2 — Automatic SQLite Migration (Schema v5 → v7)

No manual SQL is required. On first startup of `v2.0.0`:

1. **Automatic Pre-Migration Snapshot**: Keyway creates a WAL-consistent snapshot at `<data-dir>/keyway.db.pre-v7.bak` (mode `0600`) via `VACUUM INTO` before modifying any table.
2. **Schema v5 → v6**: Migrates existing `share_links` rows to the four-axis model (`target_type='service'`, `network='public'`, `gate='secret'`, `capability='realtime'` if `allow_ws=1` else `'readonly'`). Existing `/s/<token>` share links continue to work transparently and auto-normalize `/s/<token>` → `/s/<token>/`.
3. **Schema v6 → v7**: Normalizes legacy `audit_events.ts` timestamps to fixed-width UTC nanoseconds and adds composite audit indexes.
4. **Zero Data Loss**: Your owner account, password hash, TOTP secret, Passkeys, mounted services, access tokens, settings, and Web Push subscriptions are **100% preserved**.

---

### Step 3 — Breaking Route & Endpoint Changes (Post-Upgrade Checklist)

Mounted service URLs (`/p/<slug>/`) and `root_paths` remain **unchanged**. Update external bookmarks, probes, and scripts for the moved **System Control Plane (`/_/*`)**:

| Surface | v1.2.x | v2.0.0 | Compatibility / Action Needed |
| --- | --- | --- | --- |
| **Console UI** | `/` | **`/_/`** | `GET /` automatically `302` redirects logged-in owners to `/_/`; update browser bookmarks if desired. |
| **Setup / Login / 2FA / Logout** | `/setup`, `/login`, `/login/2fa`, `/logout` | **`/_/auth/setup`**, **`/_/auth/login`**, **`/_/auth/2fa`**, **`/_/auth/logout`** | Automatic redirects from `/` and `/p/*`; update any custom login links. |
| **Health Probe** | `/healthz` | **`/_/healthz`** | **Action required**: Update Uptime Kuma, Caddy/Nginx/HAProxy upstream checks, Kubernetes/Docker probes, and custom monitoring scripts. |
| **Admin REST & Push API** | `/api/*` (e.g. `POST /api/push/notify`) | **`/_/api/*`** (e.g. **`POST /_/api/push/notify`**) | **Action required**: Update external CI/CD or cron webhook scripts calling `/api/push/notify` or other gateway APIs. Backend `/api/*` routes now proxy with zero collision. |
| **Per-Service Mobile PWA** | `/app/<slug>` | **`/_/app/<slug>`** | **Action required**: Re-add previously pinned per-service iOS/Android Home Screen icons from Console **Add to Home Screen** (`/_/app/<slug>`). |
| **Mounted Services** | `/p/<slug>/` | **`/p/<slug>/`** | **Unchanged**. Bare `GET /<slug>` also `302`-redirects to `/p/<slug>/` when authorized or public/LAN. |
| **Guest Share Links** | `/s/<token>` (302 → `/p/`) | **`/s/<key>/`** (isolated proxy) | Existing v1.2 `/s/<token>` links remain valid and auto-normalize to `/s/<token>/`. CLI `keyway share create` remains supported as an alias alongside the new smart `keyway share <target>`. |

---

### Step 4 — Verify After Upgrade

```bash
keyway version
curl -fsS http://127.0.0.1:1314/_/healthz && echo ""
keyway doctor
```

Expected health check output:

```json
{"ok":true,"version":"v2.0.0"}
```

If you run a reverse proxy (Caddy, Nginx, Cloudflare Tunnel, Tailscale Serve) in front of Keyway, also confirm your public URL:

```bash
curl -fsS https://gateway.example.com/_/healthz && echo ""
```

---

### Rollback to v1.2.0 (If Needed)

Because Schema v7 cannot be opened by `v1.2.0`, restore the automatic pre-migration snapshot before downgrading the binary:

```bash
# 1. Stop the daemon
systemctl --user stop keyway 2>/dev/null || \
  launchctl bootout "gui/$(id -u)" ~/Library/LaunchAgents/com.keyway.gateway.plist 2>/dev/null || true

# 2. Restore the pre-v7 SQLite snapshot (remove WAL/SHM sidecar files first!)
DATA_DIR="${HOME}/.local/share/keyway"
rm -f "${DATA_DIR}/keyway.db-wal" "${DATA_DIR}/keyway.db-shm"
cp "${DATA_DIR}/keyway.db.pre-v7.bak" "${DATA_DIR}/keyway.db"
chmod 0600 "${DATA_DIR}/keyway.db"

# 3. Reinstall v1.2.0 and restart
KEYWAY_VERSION=v1.2.0 curl -fsSL https://raw.githubusercontent.com/geeyu/keyway/main/scripts/install.sh | bash
keyway daemon restart
curl -fsS http://127.0.0.1:1314/healthz && echo ""
```

---

## v1.2.0

Initial public release of Keyway:

- Single-binary Go reverse proxy gateway with embedded React + Tailwind Liquid Glass Web UI and pure-Go SQLite WAL storage (Schema v5).
- 4-level access control (`private`, `lan`, `lan_only`, `public`), mandatory TOTP 2FA, WebAuthn Passkeys, scoped Access Tokens, and self-hosted Web Push notifications.
- Per-service installable mobile PWAs, temporary share links (`/s/<token>`), `keyway remote`, private ngrok `keyway expose`, `keyway daemon`, `keyway doctor`, and `keyway upgrade`.

# Keyway

**English** | [简体中文](README.zh-CN.md)

**A single-binary, personal authenticated reverse proxy gateway with a three-tier isolated routing architecture, decoupled guest sharing (`/s/<key>/`), native static hosting, embedded Liquid Glass PWA console, and pure-Go SQLite WAL storage.**

Drop one ~20 MB zero-dependency Go binary onto your home server, NAS, or VPS to unify all your private web apps (Jupyter, Grafana, Open WebUI, code-server, dev servers, static HTML reports, admin dashboards) behind one clean gateway — complete with 4-level access control, mandatory TOTP 2FA + FaceID/TouchID Passkeys, self-hosted Web Push notifications, decoupled four-axis guest sharing, per-service installable mobile PWAs, and a built-in private ngrok (`keyway expose`).

---

## Three-Tier Routing & Key Features

Keyway cleanly separates its URL space into three isolated planes so internal apps, gateway management, and guest links never collide:

| Plane | Prefix | What Lives Here |
| --- | --- | --- |
| **System Control Plane** | `/_/*` | Console SPA (`/_/`), Auth & 2FA (`/_/auth/*`), Admin API (`/_/api/*`), Per-service PWA Shells (`/_/app/<slug>`), Health (`/_/healthz`) |
| **Mounted Services** | `/p/<slug>/*` | Long-lived reverse-proxied services & zero-process native static sites (`--static`), governed by 4 access modes |
| **Decoupled Shares** | `/s/<key>/*` | Standalone proxy or static shares for **any** internal URL, local file/dir, local port, or service subpath — zero pollution of your Services list |

### Core Capabilities

- **Single ~20 MB Zero-Dependency Binary**: Static Go binary (`CGO_ENABLED=0`) embedding the React + Tailwind Liquid Glass Web UI and pure-Go SQLite WAL (`keyway.db`, `0600`, read/write pools with `_txlock=immediate`). No Redis, Nginx, PostgreSQL, or runtime CDN required.
- **Zero-Restart Multi-Process Live Sync**: Any CLI write (`service add`, `share`, `passwd`, `2fa-reset`, `token create`) syncs to the running daemon within **2 seconds** via SQLite `PRAGMA data_version`.
- **4-Level Service Access Control (`--access`)**:
  - `private` *(default)* — Owner login required everywhere.
  - `lan` — Passwordless from LAN & mesh IPs (`10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, `100.64.0.0/10`); owner login required from public origins.
  - `lan_only` — Passwordless from LAN/mesh; strictly blocked (`403`) from public origins (including `root_paths` and public shares).
  - `public` — Passwordless HTTP (public WebSocket upgrades still require session or scoped Access Token).
- **Native Zero-Process Static Hosting (`--static`)**: Serve local HTML reports, docs, or single-page builds directly from Keyway (`scheme=static`) with no extra `nginx` or `python -m http.server`.
- **Decoupled Four-Axis Sharing (`keyway share` → `/s/<key>/`)**:
  - **Polymorphic targets**: Any internal URL (`http://127.0.0.1:8899/...`), local file/directory (`./report/`), local port (`:5173`), or registered service subpath (`reports/q4/`) — directly proxied or hosted at `/s/<key>/` with path-scoped cookies (`Path=/s/<key>/`).
  - **4 orthogonal axes**: **Network** (`--public` / `--lan`) × **Gate** (`--slug` readable / random secret `kws_...` / `--passcode auto`) × **Lifecycle** (`--ttl 15m/24h/7d/30d`, `--permanent`, `--max-uses`/`--once`) × **Capability** (`--readonly` default / `--writable` / `--realtime` WS).
- **Layered Security**: Password + mandatory TOTP 2FA + WebAuthn **Passkey (FaceID / TouchID)**, atomic session revocation on credential changes, dial-time SSRF & DNS-rebinding defense, gateway cookie/token stripping, and scoped Access Tokens (`Authorization: Bearer kw_<token>`).
- **Mobile-First PWA & Web Push**: Unified Keep-Alive workspace shell, standalone per-service mobile PWAs (`/_/app/<slug>`), and self-hosted **Web Push notifications** (`keyway notify`, `keyway remote notify`, or `POST /_/api/push/notify`).
- **One Binary = Server + Laptop Client**: Install the exact same `keyway` binary on your daily laptop to control your gateway over SSH (`keyway remote ...`) and expose local dev ports (`keyway expose 5173 --share 1h`) with automatic route cleanup on `Ctrl+C`.

---

## Quick Start (Choose 1 Installation Method)

### 1. One-Line Installer (Recommended for Linux & macOS)

```bash
curl -fsSL https://raw.githubusercontent.com/geeyu/keyway/main/scripts/install.sh | bash
```

Downloads the matching GitHub Release tarball (`linux`/`darwin`, `amd64`/`arm64`), verifies `SHA256SUMS.txt`, and atomically installs into `~/.local/bin/keyway` (override via `KEYWAY_INSTALL_DIR` or `KEYWAY_VERSION`).

Start as a managed background daemon (`systemd --user` on Linux / `launchd` on macOS) or run in the foreground:

```bash
keyway daemon install          # background service (auto-start on boot)
# or foreground:
keyway serve --port 1314 --title "Keyway"
```

Initialize the owner account by opening `http://<host-ip>:1314/_/auth/setup` in your browser (recommended, shows TOTP QR code) or running `keyway init` in your terminal, then verify with:

```bash
curl -fsS http://127.0.0.1:1314/_/healthz && echo ""
keyway doctor
```

> **Linux headless servers**: Run `loginctl enable-linger "$USER"` once so your user systemd service stays active after SSH logout.

### 2. Docker Compose (Linux / NAS)

```bash
git clone https://github.com/geeyu/keyway.git
cd keyway
docker compose up -d
```

The default [docker-compose.yml](docker-compose.yml) uses `network_mode: host` so Keyway can proxy `127.0.0.1` services on the host directly and mounts `./data:/app/data` (container health check verifies `/_/healthz`). For macOS Docker Desktop or isolated bridge networks, switch to the commented bridge-mode block in `docker-compose.yml` and target `host.docker.internal`.

### 3. Build from Source

Requires **Go 1.26+** (and **Node.js 22+ / pnpm 10+** only if modifying the frontend under `web/`):

```bash
git clone https://github.com/geeyu/keyway.git
cd keyway
make build        # compiles single binary using committed embedded UI
# or rebuild frontend + Go binary together:
make build-all
install -m 0755 ./keyway "$HOME/.local/bin/keyway"
```

---

## Everyday CLI Cheat Sheet

### Server Management & Mounting

```bash
keyway serve [--port 1314] [--data-dir ~/.local/share/keyway] [--title "Keyway"] \
             [--public-origin https://gateway.example.com] [--trusted-proxy 127.0.0.1/32]
keyway daemon <install|status|restart|logs|uninstall>
keyway doctor [--json]                           # Binary, SQLite, /_/healthz, daemon & network diagnostics
keyway ports [--json]                            # Auto-discover listening local TCP ports

# Mount reverse-proxy or zero-process static services (live-syncs in <2s)
keyway service add --name "Jupyter" --port 8888 --path /jupyter --access lan --category "Dev"
keyway service add --name "Docs" --static /var/www/docs --path /docs --access private
keyway service <list|update|rm> [flags]

# Scoped tokens, push notifications, self-upgrade & recovery
keyway token <list|create|revoke> [flags]
keyway notify --title "Done" --body "Ready" --url "/_/"
keyway upgrade [--check] [--version vX.Y.Z]
keyway passwd / keyway 2fa-reset
```

### Decoupled Sharing (`keyway share` → `/s/<key>/`)

```bash
# Smart target auto-detection (URL / local file or dir / local port / registered service subpath)
keyway share ./showcase/                                    # Local dir -> secret 7d link (readonly)
keyway share ./summary.html --slug summary --permanent      # Local file -> permanent /s/summary/
keyway share http://127.0.0.1:8899/report/                  # Direct internal URL proxy (no Service added)
keyway share ./plan/ --slug q3-plan --passcode auto         # Passcode-protected share (6-char code)
keyway share :5173 --lan --ttl 24h --writable               # LAN-only interactive share (public -> 403)
keyway share ./incident.html --once                         # Burn-after-reading (1h, max-uses=1)
keyway share reports/q4-review/ --ttl 7d                    # Registered service subpath

# Lifecycle & verification
keyway share list   [--service <id|slug>] [--json]
keyway share check  <id | url | slug | token> [--json]      # Non-destructive check (does not consume uses)
keyway share verify <share-url> [--passcode <code>] [subpath ...]
keyway share revoke <id | slug>
keyway share clean                                          # Prune expired & exhausted shares
```

### Laptop / macOS Client (`remote` + Private ngrok `expose`)

Install the same `keyway` binary on your laptop and pair once over SSH:

```bash
keyway remote init --ssh <gateway-host> --bin ~/.local/bin/keyway \
  --public https://gateway.example.com --lan http://100.64.0.5:1314

keyway remote status
keyway remote ports
keyway remote ls
keyway remote add --name "Docs" --port 8080 --path /docs --access lan
keyway remote share docs/report.html --ttl 2h --max-uses 5
keyway remote notify --title "Build Green" --body "Preview ready" --url "/_/app/docs"
keyway remote upgrade

# Private ngrok: expose a local dev port through your gateway (Ctrl+C removes route)
keyway expose 5173 --path /demo --share 1h
keyway expose 3000 --path /dev --access lan
keyway expose 8080 --path /pub --access public
```

---

## No-Public-IP Networking Guide

Keyway works without a home public IP. Pick the networking layer that fits your region and sharing needs:

| Solution | Public IP? | Custom Domain? | Valid HTTPS? | iOS Passkey & Web Push | Guest Sharing (`/s/<key>/`) | Best For |
| --- | --- | --- | --- | --- | --- | --- |
| **Tailscale Serve** *(Recommended)* | No | No (`*.ts.net`) | **Yes (Free)** | **Full support** | Mesh only (or Funnel) | Zero-config HTTPS personal gateway everywhere |
| **NodeBaby (节点小宝)** | No | No (`100.64.x.x`) | No (HTTP) | Needs HTTPS proxy | Mesh only | Fastest zero-config mesh in mainland China |
| **Cloudflare Tunnel** (`cloudflared`) | No | Yes | **Yes (Free)** | **Full support** | **Best** | Sharing reports & previews with external guests |
| **VPS + frp / Caddy** | On VPS | Yes | **Yes (Auto TLS)** | **Full support** | **Full support** | Low-latency custom domain in mainland China |

> **HTTP vs HTTPS note**: Plain HTTP over LAN or NodeBaby (`http://100.64.0.5:1314`) works immediately for login, TOTP 2FA, proxying, and `lan`/`lan_only` passwordless access (Keyway natively trusts `100.64.0.0/10` CGNAT). Browsers and iOS require **valid trusted HTTPS** for **WebAuthn Passkeys (FaceID/TouchID)** and **Home Screen Web Push**. When terminating TLS in front of Keyway, configure `KEYWAY_PUBLIC_ORIGIN` and a narrow `KEYWAY_TRUSTED_PROXY` (e.g. `127.0.0.1/32`).

Copy-paste configurations for all four options: [skills/keyway/references/networking.md](skills/keyway/references/networking.md).

---

## Bundled Scripts, Templates & AI Agent Skill

Everything needed to deploy, verify, operate, and automate Keyway is included directly in this repository:

### Repository Scripts & Deployment Templates

| File | Purpose | Usage |
| --- | --- | --- |
| [scripts/install.sh](scripts/install.sh) | Cross-platform one-line installer (SHA-256 verified, atomic swap) | `curl -fsSL https://raw.githubusercontent.com/geeyu/keyway/main/scripts/install.sh \| bash` |
| [scripts/check-redaction.mjs](scripts/check-redaction.mjs) | Privacy & secret leak guard (scans tracked files + optional local rules) | `node scripts/check-redaction.mjs --files-only` |
| [Makefile](Makefile) | Standardized build, test, race, vet, fmt & web build targets | `make build`, `make build-all`, `make check` |
| [Dockerfile](Dockerfile) & [docker-compose.yml](docker-compose.yml) | Multi-stage `alpine` container image + host/bridge Compose setup (`/_/healthz`) | `docker compose up -d` |
| [deploy/keyway.service.example](deploy/keyway.service.example) | Reference Linux `systemd --user` unit (also generated via `keyway daemon install`) | `cp deploy/keyway.service.example ~/.config/systemd/user/keyway.service` |
| [deploy/com.keyway.plist.example](deploy/com.keyway.plist.example) | Reference macOS `launchd` LaunchAgent plist | `~/Library/LaunchAgents/com.keyway.gateway.plist` |

### Bundled AI Agent Skill (`skills/keyway/`)

Keyway ships a ready-to-install Agent Skill in **[skills/keyway/](skills/keyway/)** (plus workspace mirror [.agents/skills/keyway/SKILL.md](.agents/skills/keyway/SKILL.md)):

- [skills/keyway/SKILL.md](skills/keyway/SKILL.md) — End-to-end decision tree (`doctor` → install → setup → networking → service mounting → decoupled sharing → mobile PWA → upgrades)
- [skills/keyway/references/networking.md](skills/keyway/references/networking.md) — Tailscale Serve, NodeBaby, Cloudflare Tunnel, and frp+Caddy configs
- [skills/keyway/references/client-and-mobile.md](skills/keyway/references/client-and-mobile.md) — Service flags, `--static`, `remote`/`expose`, `keyway share`, PWA & Push
- [skills/keyway/references/ops-and-upgrade.md](skills/keyway/references/ops-and-upgrade.md) — `doctor`, `daemon`, `upgrade`, tokens, WAL-safe backup/restore & troubleshooting

**Install the Skill locally for Claude Code, Codex, Antigravity, Cursor, or Paseo:**

```bash
# Option 1: Install directly via skills CLI
npx skills add geeyu/keyway

# Option 2: Copy from a cloned repo into your shared agent skills directory
git clone https://github.com/geeyu/keyway.git
mkdir -p ~/.agents/skills && cp -R keyway/skills/keyway ~/.agents/skills/keyway
# (For Claude Code user skills, also/instead copy to ~/.claude/skills/keyway)
```

Once installed, simply ask your AI agent: *"Deploy Keyway on this server, wire up Tailscale Serve, and mount my running local services."*

---

## Documentation & Architecture Index

- **[CHANGELOG.md](CHANGELOG.md)** — Release history, v2.0.0 highlights, and complete **v1.2.x → v2.0.0 migration & rollback guide**
- **[ARCHITECTURE.md](ARCHITECTURE.md)** — 3-tier routing flow, DDD bounded contexts, dependency DAG, SQLite v7 schema & concurrency model, and security boundaries
- **[DESIGN.md](DESIGN.md)** — W3C DTCG design token system, typography, surface hierarchy, and accessibility baseline
- **[AGENTS.md](AGENTS.md)** — Repository layout, coding conventions, hard invariants, and pre-commit checks

---

## Upgrades & CI Guardrails

- **Server (v2.0+)**: `keyway upgrade` (or re-run `scripts/install.sh`) — pre-upgrade SQLite backup, SHA-256 check, atomic binary swap, and daemon restart.
- **From Laptop (v2.0+)**: `keyway remote upgrade`.
- **Docker**: `git pull --ff-only && docker compose build --pull && docker compose up -d`.
- **Upgrading from v1.2.x → v2.0.0**: Because `v2.0.0` moved health probes from `/healthz` to `/_/healthz`, running plain `keyway upgrade` on `v1.2.x` triggers an automatic rollback. Upgrade cleanly with:
  ```bash
  keyway upgrade --no-restart && keyway daemon restart
  ```
  *(SQLite automatically snapshots `keyway.db.pre-v7.bak` and migrates Schema v5 → v7 with zero data loss; existing `/p/<slug>/` services and `/s/<token>` share links stay valid. Update external `/healthz` probes → `/_/healthz`, `POST /api/push/notify` → `POST /_/api/push/notify`, and pinned `/app/<slug>` mobile PWAs → `/_/app/<slug>`. Full guide & rollback steps: [CHANGELOG.md](CHANGELOG.md#upgrading-from-v12x-to-v200).)*
- **CI Guardrails**: Every push/PR runs `gofmt`, `go vet`, `go test -race`, cross-platform builds (`linux/amd64`, `darwin/arm64`, `windows/amd64`), `pnpm typecheck`, and `node scripts/check-redaction.mjs --files-only`.

## License

[MIT](LICENSE) © 2026 geeyu

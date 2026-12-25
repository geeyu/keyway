# Keyway

**English** | [简体中文](README.zh-CN.md)

**A single-binary, personal authenticated reverse proxy gateway with an embedded iOS 26 Liquid Glass Web UI and pure-Go SQLite storage.**

Drop one ~20 MB zero-dependency Go binary onto your home server, NAS, or VPS to unify all your private web apps (Jupyter, Grafana, code-server, dev servers, static HTML reports, admin dashboards) behind one clean gateway — complete with 4-level access control, mandatory TOTP 2FA + FaceID/TouchID Passkeys, self-hosted Web Push notifications, shell-less guest share links, per-service installable mobile PWAs, and a built-in private ngrok (`keyway expose`).

---

## Key Features

- **Single ~20 MB Zero-Dependency Binary**: Static Go binary with an embedded React + Tailwind iOS 26 Liquid Glass Web UI and pure-Go SQLite WAL (`keyway.db`, `0600`). No Redis, Nginx, PostgreSQL, or external CDN required.
- **Zero-Restart Live Sync**: Any CLI write (`service add`, `passwd`, `2fa-reset`, `share create`, `token create`) syncs to the running daemon within **2 seconds** via SQLite `PRAGMA data_version`.
- **4-Level Access Modes**:
  - `private` — Owner login required everywhere (default).
  - `lan` — Passwordless from LAN & mesh IPs (`10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, `100.64.0.0/10`); login required from public origins.
  - `lan_only` — Passwordless from LAN/mesh; blocked (`403`) from public origins.
  - `public` — Passwordless HTTP (WebSocket upgrades still require session or scoped Access Token).
- **Layered Authentication**: Password + mandatory TOTP 2FA + WebAuthn **Passkey (FaceID / TouchID)**, session revocation on credential changes, and scoped Access Tokens (`Authorization: Bearer kw_<token>` or `?token=kw_<token>`) isolated from admin APIs.
- **Shell-Less Guest Share Links (`/s/<token>`)**: Mint time-limited, use-capped links scoped to a whole service **or a single file / subpath** (`--path /2026-q1/report.html`) without exposing your gateway console or sibling routes.
- **Mobile-First PWA & Web Push**:
  - Unified Workspace Shell with persistent navigation & Keep-Alive app switching.
  - Install Keyway or any individual service (`/app/<slug>`) as a standalone Home Screen mobile PWA with custom icon.
  - Built-in **Web Push notifications** (self-hosted Bark alternative) via `keyway notify`, `keyway remote notify`, or `POST /api/push/notify`.
- **One Binary = Server + Laptop Client**: Install the exact same `keyway` binary on your daily laptop to manage your gateway over SSH (`keyway remote ...`) and expose local dev ports (`keyway expose 5173 --share 1h`) with automatic route cleanup on `Ctrl+C`.

---

## Installation (Choose 1)

### 1. One-Line Installer (Recommended for Linux & macOS)

```bash
curl -fsSL https://raw.githubusercontent.com/geeyu/keyway/main/scripts/install.sh | bash
```

Downloads the matching GitHub Release tarball, strictly verifies `SHA256SUMS.txt`, and atomically installs into `~/.local/bin/keyway` (override with `KEYWAY_INSTALL_DIR` or `KEYWAY_VERSION`).

Start as a background daemon (systemd user service on Linux / launchd on macOS) or run in the foreground:

```bash
keyway daemon install          # background service (auto-start on boot)
# or foreground:
keyway serve --port 1314 --title "Keyway"
```

Initialize the owner account by opening `http://<host-ip>:1314/setup` in your browser (recommended, shows TOTP QR code) or running `keyway init` in your terminal.

> **Linux headless servers**: Run `loginctl enable-linger "$USER"` once so your user systemd service stays active after SSH logout.

### 2. Docker Compose (Linux / NAS)

```bash
git clone https://github.com/geeyu/keyway.git
cd keyway
docker compose up -d
```

The default [docker-compose.yml](docker-compose.yml) uses `network_mode: host` so Keyway can proxy `127.0.0.1` services on the host directly and mounts `./data:/app/data`. For macOS Docker Desktop or isolated bridge networks, uncomment the bridge-mode block in `docker-compose.yml` and target `host.docker.internal`.

### 3. Build from Source

Requires **Go 1.26+** (and **Node.js 22+ / pnpm 10+** only if modifying the frontend under `web/`):

```bash
git clone https://github.com/geeyu/keyway.git
cd keyway
make build        # compiles single binary using committed embedded UI
# or rebuild UI + Go binary together:
make build-all
```

---

## One Binary = Server + Client

### Server Commands

```bash
keyway serve [--port 1314] [--data-dir ~/.local/share/keyway] [--title "Keyway"] \
             [--public-origin https://gateway.example.com] [--trusted-proxy 127.0.0.1/32]
keyway daemon <install|status|restart|logs|uninstall>
keyway doctor [--json]                           # Environment, DB, port & proxy diagnostics
keyway ports [--json]                            # Auto-discover listening local TCP ports
keyway service <list|add|update|rm> [flags]      # Manage proxied routes (live-syncs in <2s)
keyway share <list|create|revoke> [flags]        # Temporary shell-less guest links (/s/<token>)
keyway token <list|create|revoke> [flags]        # Scoped tokens for CLI / WebSocket / Push API
keyway notify --title "Done" --body "Ready"      # Send Web Push to all subscribed devices
keyway upgrade [--check] [--version vX.Y.Z]      # Self-upgrade (backup + SHA-256 + atomic swap)
keyway passwd / keyway 2fa-reset                 # Emergency credential recovery
```

### Laptop / macOS Client Commands (`remote` + Private ngrok `expose`)

Install the same `keyway` binary on your laptop and pair once over SSH:

```bash
# Configure remote gateway once (~/.config/keyway/remote.json, 0600)
keyway remote init --ssh <gateway-host> --bin ~/.local/bin/keyway \
  --public https://gateway.example.com --lan http://100.64.0.5:1314

# Manage the remote server without writing SSH commands
keyway remote status
keyway remote ports
keyway remote ls
keyway remote add --name "Docs" --port 8080 --path /docs --access lan
keyway remote share create --service docs --path /report.html --ttl 2h --max-uses 5
keyway remote notify --title "Build Green" --body "Preview ready" --url "/app/docs"
keyway remote upgrade

# Private ngrok: expose a local dev port through your gateway (Ctrl+C removes route)
keyway expose 5173 --path /demo --share 1h       # Private + 1-hour guest share link
keyway expose 3000 --path /dev --access lan      # Passwordless on LAN/mesh, login on public
keyway expose 8080 --path /pub --access public   # Public HTTP preview
```

---

## No-Public-IP Networking Guide

Keyway works without a home public IP. Pick the networking layer that matches your region and sharing needs:

| Solution | Public IP? | Custom Domain? | Valid HTTPS? | iOS Passkey & Web Push | Guest Sharing (`/s/<token>`) | Best For |
| --- | --- | --- | --- | --- | --- | --- |
| **Tailscale Serve** *(Recommended)* | No | No (`*.ts.net`) | **Yes (Free)** | **Full support** | Mesh only (or Funnel) | Zero-config HTTPS personal gateway everywhere |
| **NodeBaby (节点小宝)** | No | No (`100.64.x.x`) | No (HTTP) | Needs HTTPS proxy | Mesh only | Fastest zero-config mesh in mainland China |
| **Cloudflare Tunnel** (`cloudflared`) | No | Yes | **Yes (Free)** | **Full support** | **Best** | Sharing reports & previews with external guests |
| **VPS + frp / Caddy** | On VPS | Yes | **Yes (Auto TLS)** | **Full support** | **Full support** | Low-latency custom domain in mainland China |

> **HTTP vs HTTPS note**: Plain HTTP over LAN or NodeBaby (`http://100.64.0.5:1314`) works immediately for login, TOTP 2FA, proxying, and `lan` / `lan_only` passwordless access (Keyway natively trusts `100.64.0.0/10` CGNAT). However, browsers and iOS strictly require **valid trusted HTTPS** (such as Tailscale Serve `*.ts.net`, Cloudflare Tunnel, or Caddy) for **WebAuthn Passkeys (FaceID/TouchID)** and **Home Screen Web Push notifications**. Whenever terminating TLS in front of Keyway, set `KEYWAY_PUBLIC_ORIGIN` (e.g. `https://gateway.example.com`) and a narrow `KEYWAY_TRUSTED_PROXY` (e.g. `127.0.0.1/32`).

See [skills/keyway/references/networking.md](skills/keyway/references/networking.md) for copy-paste configurations for all four options.

---

## AI Agent Skill

Keyway ships a complete, structured Agent Skill at **[skills/keyway/SKILL.md](skills/keyway/SKILL.md)** (plus deep reference guides in [skills/keyway/references/](skills/keyway/references/)):

- [skills/keyway/SKILL.md](skills/keyway/SKILL.md) — End-to-end decision tree (`keyway doctor` → install → setup → networking → service mounting → mobile PWA → upgrades)
- [skills/keyway/references/networking.md](skills/keyway/references/networking.md) — Tailscale Serve, NodeBaby, Cloudflare Tunnel, and frp+Caddy configs
- [skills/keyway/references/client-and-mobile.md](skills/keyway/references/client-and-mobile.md) — Service flags, `remote` / `expose`, scoped shares, PWA & Push
- [skills/keyway/references/ops-and-upgrade.md](skills/keyway/references/ops-and-upgrade.md) — `doctor`, `daemon`, `upgrade`, tokens, backup/restore & troubleshooting

Point **Claude Code**, **Codex**, **Antigravity**, or **Paseo** at `skills/keyway/SKILL.md` and ask it to *"deploy Keyway on this server, wire up Tailscale Serve, and mount my running local services"* — the agent handles pre-flight checks, installation, port discovery, and verification automatically.

---

## Upgrades & Security Architecture

### Upgrades
- **Server**: Run `keyway upgrade` (or re-run `scripts/install.sh`) — fetches the latest release, verifies `SHA256SUMS.txt`, atomically swaps the binary, and restarts the managed daemon.
- **From Laptop**: Run `keyway remote upgrade`.
- **Docker**: `git pull --ff-only && docker compose build --pull && docker compose up -d`.

### Security Architecture Summary
- **Single Source of Truth**: All accounts, services, tokens, shares, sessions, settings, and audit logs live in `<data-dir>/keyway.db` (SQLite WAL, `0600` file permissions).
- **SSRF & Self-Loop Defense**: Backend targets are restricted to loopback, RFC1918 LAN, and RFC6598 CGNAT (`100.64.0.0/10`), re-verified at dial time to defeat DNS rebinding, with cloud metadata (`169.254.0.0/16`, `fe80::/10`) and gateway self-loops blocked.
- **Strict Protocol Boundaries**: WebSockets are never anonymous; all gateway cookies (`kw_*`) are stripped before forwarding upstream; Access Tokens cannot access admin `/api/*` routes (only proxied services + `POST /api/push/notify`); same-origin CSRF checks guard state-changing requests.
- **CI Guardrails**: Every push/PR runs `go vet`, `go test -race`, `pnpm typecheck`, cross-platform build checks, and `node scripts/check-redaction.mjs --files-only`.

---

## License

[MIT](LICENSE) © 2026 geeyu

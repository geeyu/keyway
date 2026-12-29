---
name: keyway
description: >-
  Install, configure, expose, and operate Keyway — the single-binary personal
  authenticated reverse proxy gateway (iOS 26 Liquid Glass Web UI + pure-Go
  SQLite WAL). Use when a user asks an AI Agent to deploy Keyway on a server or
  NAS, set up no-public-IP HTTPS networking (Tailscale Serve / NodeBaby /
  Cloudflare Tunnel / frp+Caddy), discover and mount local services, set up
  laptop remote control or private ngrok (`keyway expose`), enable mobile PWA /
  Passkey / Web Push, or run upgrades and recovery.
---

# `keyway` — Agent Deployment, Networking & Operations Skill

Keyway is a **single-owner, zero-dependency Go binary (~20 MB)** with an embedded iOS 26 Liquid Glass Web UI and pure-Go SQLite WAL storage (`<data-dir>/keyway.db`, mode `0600`). CLI changes live-sync to the running gateway within **2 seconds** via SQLite `PRAGMA data_version` — no restarts or config files required. The **exact same binary** works as both the **Server** and the **Laptop Client** (`remote` + `expose`).

---

## 0. Mandatory Pre-Flight Doctor (Run First!)

Do not guess environment state. Run the built-in doctor if `keyway` is already installed, or inspect OS, architecture, and port `1314` before installing:

```bash
# If keyway is already installed:
keyway doctor --json
keyway version

# If installing fresh:
uname -sm
ss -tlnp 2>/dev/null | grep :1314 || lsof -nP -iTCP:1314 -sTCP:LISTEN 2>/dev/null || echo "port 1314 free"
command -v curl tar && (command -v sha256sum || command -v shasum)
```

**Stop and guide the user before proceeding if:**
- Port `1314` is already occupied → pick a free port (e.g. `--port 1315` or `KEYWAY_PORT=1315`).
- Architecture is outside `linux|darwin` + `amd64|arm64` → guide building from source (`go 1.26+`, `make build`) or downloading the Windows `.zip` from GitHub Releases.

---

## 1. Install Server (Choose 1)

Ask the user whether they prefer a native binary (recommended for Linux/macOS/VPS) or Docker (recommended for NAS).

### Option A: One-Line Installer + Background Daemon (Recommended)

```bash
curl -fsSL https://raw.githubusercontent.com/geeyu/keyway/main/scripts/install.sh | bash
keyway daemon install
# Or run in foreground to test first: keyway serve --port 1314
```

### Option B: Docker Compose (Linux / NAS)

```bash
git clone https://github.com/geeyu/keyway.git && cd keyway
docker compose up -d
```

> Default `docker-compose.yml` uses `network_mode: host` so Keyway can reach `127.0.0.1` services directly and scan host ports. For macOS Docker Desktop, switch to the commented bridge-mode block and point targets at `host.docker.internal`.

### Option C: Build from Source (Go 1.26+)

```bash
git clone https://github.com/geeyu/keyway.git && cd keyway
make build
install -m 0755 ./keyway "$HOME/.local/bin/keyway"
keyway daemon install
```

### Verify Server Is Alive (Required)

```bash
curl -fsS http://127.0.0.1:1314/_/healthz && echo ""
keyway doctor --json
```

---

## 2. First-Run Setup (Owner Account + Mandatory TOTP)

Guide the user to initialize the owner account via **either** method:

- **Browser (Recommended)**: Open `http://<host-ip>:1314/_/auth/setup`, create username + password (min 8 chars), and scan the TOTP QR code.
- **Headless CLI**: Run `keyway init --username owner` (directly creates owner in SQLite; running daemon syncs automatically).

> **Important reminder for the user**: Save the TOTP QR code or secret in an authenticator app (Apple Passwords, 1Password, Bitwarden, Google Authenticator) before closing `/_/auth/setup`. **Never log, echo, or commit passwords, TOTP secrets, or `kw_` tokens.**

---

## 3. No-Public-IP Networking Decision Tree (Ask User First!)

Before configuring remote access, **ask the user** two questions: *(1) Are you accessing from mainland China or globally?* *(2) Do you need to share `/s/<key>/` links with external guests?*

| Option | Public IP? | Custom Domain? | Valid HTTPS? | iOS Passkey & Web Push | Guest Sharing | Best For |
| --- | --- | --- | --- | --- | --- | --- |
| **A. Tailscale Serve** *(Recommended)* | No | No (`*.ts.net`) | **Yes (Free)** | **Full support** | Mesh only (or Funnel) | Default zero-config HTTPS personal gateway |
| **B. 节点小宝 (NodeBaby)** | No | No (`100.64.x.x`) | No (HTTP) | Needs HTTPS proxy | Mesh only | Fastest zero-config mesh in mainland China |
| **C. Cloudflare Tunnel** (`cloudflared`) | No | Yes | **Yes (Free)** | **Full support** | **Best (`/s/<key>/`)** | Sharing reports/previews with external guests |
| **D. VPS + frp / Caddy** | On VPS | Yes | **Yes (Auto TLS)** | **Full support** | **Full support** | Low-latency custom domain in mainland China |

- **Option A quick start**: `tailscale serve --bg 1314` → copy the `https://<host>.<tailnet>.ts.net` URL into Keyway **Settings → `public_origin`** and set `trusted_proxy=127.0.0.1/32,::1/128`.
- **Option B quick start**: Install NodeBaby on host + phone → visit `http://100.64.0.5:1314` immediately (Keyway natively trusts `100.64.0.0/10` CGNAT for `lan` / `lan_only` modes).
- **Full configs for all 4 options** → see [../../../skills/keyway/references/networking.md](../../../skills/keyway/references/networking.md).

---

## 4. Auto-Discover & Mount Services + Laptop Client

### Discover & Register Services on the Server (Zero-Restart Live Sync)

```bash
# 1. Scan active local TCP listeners (machine-readable)
keyway ports --json

# 2. Mount a reverse-proxy or native static service (live-syncs in <2s; accessed at /p/<slug>/ and /_/app/<slug>)
keyway service add \
  --name "Jupyter" \
  --host 127.0.0.1 \
  --port 8888 \
  --path /jupyter \
  --access lan \
  --category "Dev"

# Native zero-process static directory/file hosting:
keyway service add \
  --name "Docs" \
  --static /var/www/docs \
  --path /docs \
  --access private
```

- **4 Access Modes**: `private` (owner login) · `lan` (LAN/mesh passwordless, public requires login) · `lan_only` (LAN/mesh only, public gets `403`) · `public` (HTTP passwordless; WebSockets still require auth).
- **SSRF Guard**: Backend `host` must be loopback, RFC1918 private LAN, or `100.64.0.0/10` mesh IP, and must never point to Keyway's own listen port (`1314`).

### Daily Laptop / macOS Client (`remote` + Private ngrok `expose`)

Install the **same `keyway` binary** on the user's laptop (`install.sh`), then pair once over SSH:

```bash
keyway remote init --ssh <gateway-host> --bin ~/.local/bin/keyway \
  --public https://gateway.example.com --lan http://100.64.0.5:1314
keyway remote status
keyway expose 5173 --path /demo --share 1h   # private ngrok; Ctrl+C cleans up route
```

> **Decoupled Sharing (`keyway share` → `/s/<key>/`)**: Share any internal URL (`keyway share http://127.0.0.1:3000/page --slug demo --permanent`), local static file/dir (`keyway share ./showcase/ --passcode auto`), local port (`keyway share :5173 --lan --writable`), or registered service subpath (`keyway share reports/demo/ --once`) directly at `/s/<key>/` without creating or mutating any `Service` row — orthogonal `network` (`public`/`lan`), `gate` (`open`/`secret`/`passcode`), `lifecycle` (`ttl`/`--permanent`/`--max-uses`), and `capability` (`readonly`/`interactive`/`realtime`), plus `list`, `check`, `verify`, `revoke`, and `clean`.

Full service flags, share links, and client recipes → [../../../skills/keyway/references/client-and-mobile.md](../../../skills/keyway/references/client-and-mobile.md).

---

## 5. Mobile PWA, FaceID Passkey & Web Push

1. Open Keyway Console → **Me → Install App / Scan QR** on iOS Safari (or Android Chrome) → **Add to Home Screen**. Individual services can also be installed as standalone PWAs via `/_/app/<slug>`.
2. Confirm Keyway is reached over **valid HTTPS** (not self-signed, not plain HTTP) and `public_origin` matches the browser URL exactly.
3. Enroll **Passkey (FaceID / TouchID)** in **Me → Security → Passkeys** for one-tap biometric login.
4. Enable **Web Push** in **Me → Security → Notifications** (on iOS 16.4+, must be opened from the Home Screen PWA), then test:
   ```bash
   keyway notify --title "Keyway Ready" --body "Push notifications active" --url "/_/"
   ```

---

## 6. Day-2 Upgrades, Tokens & Emergency Recovery

```bash
keyway upgrade              # Self-upgrade server binary (SHA-256 verified, atomic swap)
keyway remote upgrade       # Trigger server upgrade remotely from laptop
keyway passwd               # Reset owner password (revokes all active sessions)
keyway 2fa-reset            # Reset TOTP (next login forces 2FA re-enrollment)
sqlite3 ~/.local/share/keyway/keyway.db ".backup /tmp/keyway-backup.db"
```

---

## Reference Guides

| Topic | Reference File |
| --- | --- |
| Tailscale Serve, NodeBaby, Cloudflare Tunnel, frp+Caddy, HTTPS matrix | [../../../skills/keyway/references/networking.md](../../../skills/keyway/references/networking.md) |
| Service flags, 4-level access, laptop `remote` / `expose`, shares, PWA & Push | [../../../skills/keyway/references/client-and-mobile.md](../../../skills/keyway/references/client-and-mobile.md) |
| `doctor`, `daemon`, `upgrade`, Access Tokens, backup/restore & troubleshooting | [../../../skills/keyway/references/ops-and-upgrade.md](../../../skills/keyway/references/ops-and-upgrade.md) |

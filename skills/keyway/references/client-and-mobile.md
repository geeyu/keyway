# Keyway Service Mounting, Laptop Client & Mobile PWA Guide

This reference covers mounting backend services, controlling a remote Keyway gateway from your laptop, exposing local dev ports via private ngrok (`keyway expose`), creating scoped guest share links, and setting up Mobile PWA + FaceID Passkey + Web Push.

---

## 1. Discovering & Mounting Services

### Auto-Discover Local Listening Ports

```bash
keyway ports          # Human-readable table
keyway ports --json   # Machine-readable JSON for AI Agents
```

### Register a Service (Live-Syncs in <2s, Zero Restart)

```bash
keyway service add \
  --name "Jupyter Lab" \
  --host 127.0.0.1 \
  --port 8888 \
  --path /jupyter \
  --access lan \
  --category "Dev Tools" \
  --description "Interactive notebooks"
```

### 4-Level Access Policy (`--access`)

| Mode | Direct LAN / Mesh (`10.x`, `192.168.x`, `100.64.0.0/10`) | Public / Proxy Origin (`X-Forwarded-For`) | WebSocket Upgrade |
| --- | --- | --- | --- |
| `private` *(default)* | Owner login required | Owner login required | Session or Access Token |
| `lan` | Passwordless | Owner login required | Session or Access Token |
| `lan_only` | Passwordless | Blocked (`403 Forbidden`) | Session or Access Token |
| `public` | Passwordless HTTP | Passwordless HTTP | **Still requires Session or Access Token** |

### Common Optional Service Flags

| Use Case | Flag(s) | Notes |
| --- | --- | --- |
| Built-in icon | `--icon preset:code` | Supports built-in icons; empty auto-fetches favicon; `none` uses monogram |
| Single HTML report / static entry | `--websocket=false --backend-path /report.html` | Sub-assets resolve relative to the HTML file directory |
| Backend mounted on a subpath | `--backend-path /api/v1` | `/p/<slug>/x` forwards to `/api/v1/x` |
| Backend validates `Host` header | `--preserve-host` | Preserves incoming `Host` and `Origin` |
| Self-signed local HTTPS backend | `--scheme https --insecure-skip-verify` | Safe for local HTTPS backends |
| Root-level webhook passthrough | `--root-paths /webhook,/health` | Passes plain HTTP on gateway root; cannot claim reserved paths |
| HTTP health probe | `--health-path /healthz` | Overrides default TCP port check on Console cards |
| Bandwidth cap | `--bw-limit 10485760` | Shared per-service cap in bytes/sec (example: 10 MB/s) |

### Manage Existing Services

```bash
keyway service list [--json]
keyway service update --id <service-id> --port <NEW_PORT> --access private
keyway service rm <service-id>
```

> **SSRF & Self-Loop Guard**: `--host` only accepts loopback (`127.0.0.1`, `localhost`, `::1`), RFC1918 private LAN (`10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`), or CGNAT mesh (`100.64.0.0/10`). Public IPs, cloud metadata (`169.254.169.254`), and pointing to Keyway's own listen port (`1314`) are blocked.

---

## 2. Laptop / macOS Client Setup (`keyway remote`)

The **same `keyway` binary** acts as your remote CLI controller — no hand-written SSH commands needed.

### Step 1: Install `keyway` on Your Laptop

```bash
curl -fsSL https://raw.githubusercontent.com/geeyu/keyway/main/scripts/install.sh | bash
```

### Step 2: Ensure Passwordless SSH Access

Verify `ssh -o BatchMode=yes <gateway-host> 'echo ok'` succeeds (configure `~/.ssh/config` with a short host alias like `gateway`).

### Step 3: Initialize Remote Config Once (`~/.config/keyway/remote.json`, mode `0600`)

```bash
keyway remote init \
  --ssh gateway \
  --bin ~/.local/bin/keyway \
  --public https://gateway.example.com \
  --lan http://100.64.0.5:1314
```

### Daily Remote Management Commands

```bash
keyway remote status                                            # Daemon health + service list
keyway remote ports                                             # Scan listening ports on server
keyway remote ls                                                # List registered services
keyway remote add --name "Docs" --port 8080 --path /docs --access lan
keyway remote update --id docs --port 8081
keyway remote rm docs
keyway remote share create --service docs --ttl 2h --max-uses 10
keyway remote notify --title "Build Green" --body "Ready to test" --url "/app/docs"
keyway remote upgrade                                           # Upgrade server remotely
```

Override the target host anytime without editing config: `KEYWAY_SSH_HOST=my-nas keyway remote status`.

---

## 3. Private ngrok: Expose Local Dev Ports (`keyway expose`)

Expose any port running on your laptop through your Keyway gateway over an SSH reverse tunnel (`ssh -N -R`). Keyway allocates a free remote loopback port, registers the route, opens the tunnel, and **automatically deletes the temporary route when you press `Ctrl+C`**.

```bash
# Private (owner login required)
keyway expose 5173

# Public preview URL (no login for HTTP)
keyway expose 5173 --path /demo --access public

# Passwordless on LAN/mesh, login required from public internet
keyway expose 3000 --path /dev --access lan

# LAN/mesh only (public internet receives 403)
keyway expose 8080 --path /internal --access lan_only

# Private + automatically mint a 1-hour guest share link (/s/<token>)
keyway expose 3000 --path /preview --share 1h --max-uses 5

# Keep route registered even after closing tunnel
keyway expose 3000 --path /demo --keep
```

---

## 4. Unified Sharing CLI (`keyway share`)

`keyway share` is the single native Go command for sharing **anything** through Keyway — internal URLs, local ports, local static files/directories, or registered services/subpaths — either as a time-limited shell-less guest link (`/s/<token>`) or as a permanent `--public` URL (`/p/<slug>/...`).

- **Smart auto-detect**: `keyway share <target>` automatically classifies internal URLs (`http://127.0.0.1:8899/foo/`), ports (`:5173`), local files/directories (`./report.html`, `./dist/`), and registered services (`reports/my-report/`).
- **Native static hosting (`scheme=static`)**: `keyway share ./dist/` or `keyway service add --static ./dist --path /docs` hosts local files/folders directly inside Keyway (with Range `206` streaming, symlink-escape protection, `AccessMode`, and `/s/` auth — zero external HTTP server required).
- **Pre-flight probe & live verification**: automatically resolves service ID or path slug, normalizes directory trailing `/` when upstream redirects, fails fast on `404`, and verifies the resulting URL via Go `net/http` Cookie Jar (skipping consumption when `--max-uses > 0`).
- **Auto-local fallback**: running `keyway remote ...` directly on the gateway host (local `keyway.db` present, no `~/.config/keyway/remote.json`) automatically executes locally without SSH.

```bash
# Smart auto-detect examples
keyway share http://127.0.0.1:8899/q1-report/ --ttl 168h          # Reuse matching service + mint & verify /s/
keyway share http://10.0.0.5:3000/demo --slug demo --public       # Convert internal URL into a permanent public URL
keyway share ./showcase/ --slug my-report --ttl 168h              # Native static host + mint & verify /s/
keyway share :5173 --ttl 1h                                       # Local port (loopback on server / SSH tunnel on laptop)
keyway share reports/q1-report/ --ttl 48h                         # Registered service subpath

# Explicit subcommands & lifecycle management
keyway share url     http://127.0.0.1:3000/page [--slug /demo] [--public | --ttl 24h] [--json]
keyway share file    ./dist/                    [--slug /docs] [--public | --ttl 168h] [--json]
keyway share port    5173                       [--slug /dev]  [--public | --ttl 1h]   [--json]
keyway share service reports --path /2026-q1/   [--ttl 48h]    [--max-uses 10]         [--json]
keyway share list    [--service reports] [--json]
keyway share check   <share-id | share-url | kws_token> [--json]  # Non-destructive (0 max_uses consumed)
keyway share verify  https://gateway.example.com/s/kws_... [sub/asset.png ...]
keyway share revoke  <share-id>
keyway share clean                                                # Prune expired & exhausted shares
```

---

## 5. Mobile PWA, Passkey (FaceID/TouchID) & Web Push

### Install on iOS / Android Home Screen
1. Log in to Keyway Console on desktop and open **Me → Install App** to display the QR code (or visit your HTTPS origin directly in iOS Safari / Android Chrome).
2. Tap **Share → Add to Home Screen** to install the unified Liquid Glass workspace shell.
3. **Per-Service Standalone Apps**: Open any service at `https://gateway.example.com/app/<slug>` and tap **Add to Home Screen** to pin that specific service as its own standalone mobile app with its own icon.

### Enable FaceID / TouchID Passkey
- Requires **valid HTTPS** (Tailscale Serve `*.ts.net`, Cloudflare Tunnel, or Caddy) and matching `public_origin`.
- Open **Me → Security → Passkeys → Add Passkey** and confirm with FaceID / TouchID / platform authenticator.

### Enable & Trigger Web Push Notifications (Self-Hosted Bark Alternative)
- On **iOS 16.4+**, you MUST open Keyway from the **Home Screen PWA icon** (not plain Safari tab) over **valid HTTPS**, then toggle **Enable Notifications** in **Me → Security → Notifications**.
- Send notifications from CLI or automated CI/cron jobs:
  ```bash
  # Local on gateway host
  keyway notify --title "Backup Done" --body "SQLite snapshot saved" --url "/"

  # From laptop
  keyway remote notify --title "Deploy Live" --body "Tap to inspect" --url "/app/grafana"

  # From any external webhook or script (using a scoped Access Token)
  curl -fsS -X POST https://gateway.example.com/api/push/notify \
    -H "Authorization: Bearer kw_<token>" \
    -H "Content-Type: application/json" \
    -d '{"title":"Alert","body":"Service restarted","url":"/"}'
  ```

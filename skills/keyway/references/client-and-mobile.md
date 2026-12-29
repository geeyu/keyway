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
| `lan` | Passwordless (HTTP + WS) | Owner login required | Direct LAN or Session / Access Token |
| `lan_only` | Passwordless (HTTP + WS) | Blocked (`403 Forbidden`) | Direct LAN only (Public blocked) |
| `public` | Passwordless (HTTP + WS) | Passwordless HTTP | **Public edge still requires Session or Access Token** |

### Common Optional Service Flags

| Use Case | Flag(s) | Notes |
| --- | --- | --- |
| Native static dir / file hosting | `--static /var/www/docs` | Zero external process; Go-native read-only static hosting (sets `scheme=static`) |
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
keyway remote share docs/report.html --ttl 2h --max-uses 5
keyway remote share http://127.0.0.1:8899/dash --slug dash --permanent
keyway remote notify --title "Build Green" --body "Ready to test" --url "/_/app/docs"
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

# Private + automatically mint a 1-hour guest share link (/s/<key>/)
keyway expose 3000 --path /preview --share 1h --max-uses 5

# Keep route registered even after closing tunnel
keyway expose 3000 --path /demo --keep
```

---

## 4. Decoupled Sharing CLI (`keyway share` → `/s/<key>/`)

`keyway share` mounts **any** shareable target — internal URL, local port, local static file/directory, or registered service/subpath — directly at **`/s/<key>/`** without creating or mutating any `Service` row:

- **Path-native proxy & static hosting**: visitors stay on `/s/<key>/` (never 302-exposing `/p/...`), so copying and forwarding the address bar always works, and unlock/visit cookies are strictly scoped to `Path=/s/<key>/` (zero multi-tab collision).
- **4 orthogonal axes**:
  - **Network**: `--public` (default: both public + LAN origins) or `--lan` (LAN/mesh only; public edge strictly returns `403`).
  - **Gate**: `--slug <name>` (readable `/s/<slug>/`), omit `--slug` (high-entropy secret `/s/kws_<hex>/`), and optional `--passcode <code|auto>` (bcrypt + per-share brute-force rate limit at `/_/auth/share-unlock`).
  - **Lifecycle**: `--ttl 15m|1h|24h|7d|30d` or `--permanent` (never expires), plus `--max-uses <N>` / `--once` (burn-after-reading).
  - **Capability**: `--readonly` (default: GET/HEAD/OPTIONS only), `--writable` (HTTP writes), or `--realtime` (HTTP writes + WebSocket).
- **Auto-local fallback**: running `keyway remote ...` directly on the gateway host automatically executes locally without SSH.

```bash
# Smart auto-detect examples
keyway share ./showcase/                                    # Native static dir -> 7d secret link (readonly)
keyway share ./summary.html --slug summary --permanent      # Native static file -> permanent /s/summary/
keyway share http://127.0.0.1:8899/q1-report/               # Direct internal URL proxy (no Service created)
keyway share http://10.0.0.5:3000/dash --slug dash --permanent
keyway share ./plan/ --slug q3-plan --passcode auto         # Passcode-protected share
keyway share :5173 --lan --ttl 24h --writable               # LAN-only interactive share (public -> 403)
keyway share ./incident.html --once                         # Burn-after-reading (1h, max-uses=1)
keyway share reports/q1-report/ --ttl 7d                    # Registered service subpath

# Explicit subcommands & lifecycle management
keyway share url|file|port|service <target> [flags]
keyway share list    [--service reports] [--json]
keyway share check   <share-id | share-url | slug | token> [--json]
keyway share verify  https://gateway.example.com/s/q3-plan/ --passcode 8421 [sub/asset.png ...]
keyway share revoke  <share-id | slug>
keyway share clean                                          # Prune expired & exhausted shares (keeps permanent)
```

---

## 5. Mobile PWA, Passkey (FaceID/TouchID) & Web Push

### Install on iOS / Android Home Screen
1. Log in to Keyway Console on desktop and open **Me → Install App** to display the QR code (or visit your HTTPS origin directly in iOS Safari / Android Chrome).
2. Tap **Share → Add to Home Screen** to install the unified Liquid Glass workspace shell.
3. **Per-Service Standalone Apps**: Open any service at `https://gateway.example.com/_/app/<slug>` and tap **Add to Home Screen** to pin that specific service as its own standalone mobile app with its own icon.

### Enable FaceID / TouchID Passkey
- Requires **valid HTTPS** (Tailscale Serve `*.ts.net`, Cloudflare Tunnel, or Caddy) and matching `public_origin`.
- Open **Me → Security → Passkeys → Add Passkey** and confirm with FaceID / TouchID / platform authenticator.

### Enable & Trigger Web Push Notifications (Self-Hosted Bark Alternative)
- On **iOS 16.4+**, you MUST open Keyway from the **Home Screen PWA icon** (not plain Safari tab) over **valid HTTPS**, then toggle **Enable Notifications** in **Me → Security → Notifications**.
- Send notifications from CLI or automated CI/cron jobs:
  ```bash
  # Local on gateway host
  keyway notify --title "Backup Done" --body "SQLite snapshot saved" --url "/_/"

  # From laptop
  keyway remote notify --title "Deploy Live" --body "Tap to inspect" --url "/_/app/grafana"

  # From any external webhook or script (using a scoped Access Token)
  curl -fsS -X POST https://gateway.example.com/_/api/push/notify \
    -H "Authorization: Bearer kw_<token>" \
    -H "Content-Type: application/json" \
    -d '{"title":"Alert","body":"Service restarted","url":"/_/"}'
  ```

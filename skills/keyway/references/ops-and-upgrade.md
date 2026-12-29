# Keyway Day-2 Operations, Upgrades, Tokens & Recovery Guide

---

## 1. Diagnostics & Logs (`keyway doctor`)

Always start troubleshooting with the machine-readable diagnostic command:

```bash
keyway doctor           # Human-readable checks
keyway doctor --json    # Structured JSON checks (binary, DB, daemon, port, origin)
curl -fsS http://127.0.0.1:1314/_/healthz && echo ""
```

### Inspecting Service Status & Logs

```bash
# Built-in cross-platform daemon commands (Linux systemd & macOS launchd)
keyway daemon status
keyway daemon logs -n 100          # Add -f to follow live logs

# Linux systemd user daemon (low-level)
systemctl --user status keyway --no-pager
journalctl --user -u keyway -n 100 --no-pager
systemctl --user reload keyway      # Sends SIGHUP for immediate reload without dropping connections

# macOS launchd user agent (low-level)
launchctl list | grep keyway
tail -n 100 ~/.local/share/keyway/keyway.log

# Docker Compose
docker compose ps
docker compose logs --tail 100 -f keyway
```

---

## 2. Background Daemon Lifecycle (`keyway daemon`)

Keyway manages its own background service unit (systemd `--user` on Linux, `launchd` LaunchAgent on macOS):

```bash
keyway daemon install      # Writes service unit, enables & starts daemon
keyway daemon status       # Shows running state & /_/healthz
keyway daemon restart      # Clean restart & /_/healthz verification
keyway daemon logs -f      # Tail recent / live daemon logs
keyway daemon uninstall    # Stops & removes service unit (preserves SQLite data)
```

> **Linux headless servers / SSH sessions**: Run `loginctl enable-linger "$USER"` once so the systemd user daemon keeps running after you log out of SSH and starts automatically on boot.

---

## 3. Upgrades (Zero-Downtime Binary Swap)

### Built-In Self-Upgrade (Recommended for v2.0+)

Checks GitHub Releases, creates a pre-upgrade SQLite backup, verifies `SHA256SUMS.txt`, atomically swaps the binary, and restarts the daemon with `/_/healthz` verification:

```bash
# Check if a newer release is available without installing
keyway upgrade --check

# On the gateway server (or pin a version with --version v2.0.0)
keyway upgrade

# Or trigger remotely from your laptop
keyway remote upgrade
```

### Upgrading from v1.2.x → v2.0.0 (Important Caveat)

`v1.2.x`'s `keyway upgrade` checks the legacy `/healthz` endpoint after restarting the daemon, which causes an automatic rollback because `v2.0.0` moved health probes to `/_/healthz`. Cross from `v1.2.x` to `v2.0.0` cleanly using `--no-restart` followed by the new binary's `daemon restart`:

```bash
# On the gateway server
keyway upgrade --no-restart && keyway daemon restart

# Or remotely from a laptop
keyway remote upgrade --no-restart && ssh <gateway-host> '~/.local/bin/keyway daemon restart'
```

On first start, `v2.0.0` automatically creates `<data-dir>/keyway.db.pre-v7.bak` (`0600`) and migrates SQLite Schema v5 → v7 without data loss. Afterward, update external `/healthz` probes → `/_/healthz`, webhook calls `POST /api/push/notify` → `POST /_/api/push/notify`, and pinned `/app/<slug>` mobile PWAs → `/_/app/<slug>`. See `CHANGELOG.md` for full route tables and rollback instructions.

### Re-Running the Installer Script

```bash
curl -fsSL https://raw.githubusercontent.com/geeyu/keyway/main/scripts/install.sh | bash
keyway daemon restart
```

Pin a specific release if needed:

```bash
KEYWAY_VERSION=v2.0.0 curl -fsSL https://raw.githubusercontent.com/geeyu/keyway/main/scripts/install.sh | bash
```

### Docker Compose Upgrade

```bash
cd /opt/keyway   # or your cloned repo directory
git pull --ff-only
docker compose build --pull
docker compose up -d
```

### Verify After Upgrade

```bash
keyway version
curl -fsS http://127.0.0.1:1314/_/healthz && echo ""
```

---

## 4. Scoped Access Tokens (Non-Browser CLI, WebSocket & Webhook)

Keyway **never allows anonymous WebSocket connections on public origins** — even when a service uses `--access public` or `--root-paths`. Issue a service-scoped Access Token for scripts, mobile apps, or WebSocket clients:

```bash
# Scoped to a single service, expires in 90 days
keyway token create \
  --name "mobile-ws" \
  --service <service-id> \
  --allow-ws=true \
  --expire-days 90

keyway token list
keyway token revoke <token-id>
```

**Security boundary**: Access Tokens can only authenticate proxied traffic for their allowed service(s) plus `POST /_/api/push/notify`. They are strictly denied access to all other admin Console `/_/api/*` endpoints.

Client usage:
- HTTP header: `Authorization: Bearer kw_<token>`
- WebSocket query param (when custom headers are unavailable): `wss://gateway.example.com/p/<slug>/ws?token=kw_<token>`

---

## 5. Emergency Credential Recovery & SQLite Backup / Restore

All state lives in one SQLite WAL database (`~/.local/share/keyway/keyway.db` or `/app/data/keyway.db`, mode `0600`). Pass `--data-dir <dir>` if your database is in a custom location.

### Forgot Password (Revokes All Existing Sessions Immediately)

```bash
keyway passwd --data-dir ~/.local/share/keyway
```

### Lost Phone / Reset 2FA (Forces TOTP Re-Enrollment on Next Login)

```bash
keyway 2fa-reset --data-dir ~/.local/share/keyway
```

### Safe Online Backup (WAL-Safe)

Do **not** raw-`cp` `keyway.db` while Keyway is writing in WAL mode. Use SQLite's online `.backup` command or Console **Me → Backup & Restore**:

```bash
sqlite3 ~/.local/share/keyway/keyway.db ".backup /tmp/keyway-backup-$(date +%Y%m%d).db"
chmod 0600 /tmp/keyway-backup-*.db
```

### Restore From Backup

```bash
# Stop the daemon first (Linux systemd / macOS launchd)
systemctl --user stop keyway 2>/dev/null || launchctl bootout "gui/$(id -u)" ~/Library/LaunchAgents/com.keyway.gateway.plist 2>/dev/null || true
rm -f ~/.local/share/keyway/keyway.db-wal ~/.local/share/keyway/keyway.db-shm
cp /tmp/keyway-backup-YYYYMMDD.db ~/.local/share/keyway/keyway.db
chmod 0600 ~/.local/share/keyway/keyway.db
keyway daemon restart
```

---

## 6. Quick Troubleshooting Reference

| Symptom | Root Cause | Fix |
| --- | --- | --- |
| SPA loads blank / static JS/CSS returns `404` | Backend expects root `/` instead of `/p/<slug>/` | Configure backend `basePath` / `base_url` to `/p/<slug>/`, or set it as **Default Service** in Console **Gateway Settings**. |
| Browser blocks `ws://` mixed content under HTTPS | Gateway behind HTTPS proxy without `public_origin` | Set `public_origin=https://gateway.example.com` and `trusted_proxy=127.0.0.1/32` in Console Settings or env vars. |
| `backend host must be loopback or private network` | SSRF protection rejecting public IP/domain | Point `--host` to `127.0.0.1`, RFC1918 LAN IP (e.g. `10.0.0.15`), or CGNAT mesh IP (`100.64.0.5`). |
| `self-loop` error when adding service | Backend port points to Keyway's own port (`1314`) | Use the actual backend service port, not Keyway's listen port. |
| Passkey (FaceID / TouchID) registration fails | Origin mismatch or non-HTTPS connection | Access via valid HTTPS (Tailscale Serve / Cloudflare / Caddy) matching `public_origin` exactly. |
| iOS Web Push toggle unavailable | Opened in Safari tab or over HTTP / self-signed cert | Use valid HTTPS, tap **Share → Add to Home Screen** on iOS 16.4+, and enable Push inside the Home Screen PWA. |
| `keyway expose` exits with port-forward error | Remote SSH server disables TCP forwarding | Ensure `AllowTcpForwarding yes` (or `remote`) in remote `/etc/ssh/sshd_config`. |

# Keyway No-Public-IP Networking & HTTPS Guide

Keyway binds locally to port `1314` by default and works with any mesh network, tunnel, or TLS-terminating reverse proxy. Always choose the topology that matches the user's network region and sharing requirements.

---

## 1. HTTP vs Valid HTTPS Capability Matrix

| Feature | Plain HTTP (LAN / NodeBaby) | Self-Signed TLS (`--tls-selfsigned`) | Valid Trusted HTTPS (Tailscale Serve / Cloudflare / Caddy) |
| --- | --- | --- | --- |
| Password + TOTP login & proxying | Yes | Yes (after browser warning) | Yes |
| `lan` / `lan_only` auto-recognition | Yes | Yes | Yes |
| WebAuthn Passkey (FaceID / TouchID) | No (except `localhost`) | Unreliable on iOS | **Yes** |
| iOS Home Screen Web Push | No | No | **Yes** |
| Secure Cookie + `wss://` without mixed-content | No | Warning | **Yes** |

**Rule of thumb**: Whenever Keyway sits behind a TLS-terminating proxy or tunnel, set **both**:
- `public_origin` → exact external origin (e.g. `https://gateway.example.com`)
- `trusted_proxy` → narrow CIDR of the local proxy (e.g. `127.0.0.1/32` or `127.0.0.1/32,::1/128`)

Never set `trusted_proxy` to `0.0.0.0/0` — doing so lets untrusted callers spoof `X-Forwarded-For` and bypass `lan` detection.

Configure via Console (**Me → Gateway Settings**), CLI flags (`--public-origin`, `--trusted-proxy`), or environment variables (`KEYWAY_PUBLIC_ORIGIN`, `KEYWAY_TRUSTED_PROXY`).

---

## 2. Option A: Tailscale Serve (Recommended Default)

Zero public IP, zero custom domain purchase, and **free, automatically renewed trusted HTTPS** (`https://<machine>.<tailnet>.ts.net`). Unlocks iOS PWA, FaceID Passkey, and Web Push immediately.

### Prerequisites
1. Install Tailscale on the server and on your phone/laptop (`https://tailscale.com/download`).
2. In the Tailscale Admin Console (**DNS** tab), enable **MagicDNS** and **HTTPS Certificates**.

### Server Setup
```bash
# Verify Tailscale is connected
tailscale status

# Expose local Keyway port 1314 over HTTPS on your tailnet
tailscale serve --bg 1314

# Inspect the assigned HTTPS origin
tailscale serve status
# Example output: https://my-server.tailnet-abc.ts.net (tailnet only)
```

### Configure Keyway Origin & Trusted Proxy
Set these in Console **Me → Gateway Settings** (or pass via daemon/compose env):
```bash
KEYWAY_PUBLIC_ORIGIN="https://my-server.tailnet-abc.ts.net"
KEYWAY_TRUSTED_PROXY="127.0.0.1/32,::1/128"
```

> **Optional public sharing**: If you later want external guests without Tailscale to open `/s/<key>/` links, you can switch to `tailscale funnel --bg 1314` (only after reviewing which services use `--access public` vs `private`/`lan_only`).

---

## 3. Option B: 节点小宝 (NodeBaby) — Zero-Config Mainland China Mesh

Ideal when you want instant P2P/relay connectivity inside mainland China with zero router configuration or domain registration.

### Setup
1. Install 节点小宝 on your Linux server / NAS and log in on your phone and laptop.
2. Note the virtual mesh IP assigned to the gateway host (for example `100.64.0.5`).
3. Open `http://100.64.0.5:1314` directly from any device in the same mesh.

### Why Keyway Works Out of the Box with NodeBaby
- Keyway natively recognizes RFC1918 LAN ranges (`10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`) **and** RFC6598 CGNAT (`100.64.0.0/10`, used by NodeBaby, Tailscale, and ZeroTier).
- Services mounted with `--access lan` or `--access lan_only` open password-free over `100.64.0.5:1314` while blocking or challenging external traffic.
- **Tip**: Pair NodeBaby (fast direct LAN/mesh access via `http://100.64.0.5:1314`) with Option C or Option D (HTTPS `public_origin`) if you also want FaceID Passkey, iOS Web Push, and guest `/s/<key>/` links!

---

## 4. Option C: Cloudflare Tunnel (`cloudflared`)

Best choice when you have a domain managed on Cloudflare and want to share temporary or permanent `/s/<key>/` links with collaborators outside your private mesh.

### Setup on the Gateway Host
```bash
# 1. Authenticate cloudflared with your Cloudflare account
cloudflared tunnel login

# 2. Create a named tunnel
cloudflared tunnel create keyway

# 3. Route your hostname to the tunnel
cloudflared tunnel route dns keyway gateway.example.com
```

Create `~/.cloudflared/config.yml` (replace `<TUNNEL_UUID>` with the UUID printed above):
```yaml
tunnel: <TUNNEL_UUID>
credentials-file: ~/.cloudflared/<TUNNEL_UUID>.json

ingress:
  - hostname: gateway.example.com
    service: http://127.0.0.1:1314
  - service: http_status:404
```

Run and verify:
```bash
cloudflared tunnel run keyway
# Or install as a system service:
# sudo cloudflared service install
```

### Configure Keyway Origin & Trusted Proxy
```bash
KEYWAY_PUBLIC_ORIGIN="https://gateway.example.com"
KEYWAY_TRUSTED_PROXY="127.0.0.1/32"
```

Because `cloudflared` connects from `127.0.0.1` and sets `X-Forwarded-For` to the visitor's real public IP, Keyway accurately distinguishes public visitors (challenging `lan` services and rejecting `lan_only` services with `403`) from direct LAN/mesh users.

---

## 5. Option D: VPS + frp + Caddy (Low-Latency Mainland China Custom Domain)

Use this when you own a small VPS with a public IP and want full control over latency and custom HTTPS domains.

### Step 1: On the VPS (`frps.toml`)
```toml
bindPort = 7000
auth.method = "token"
auth.token = "replace-with-strong-random-token"
```

### Step 2: On the Home Server / NAS (`frpc.toml`)
Forward local Keyway `127.0.0.1:1314` to VPS loopback `127.0.0.1:1314` (do **not** expose `1314` publicly on the VPS):
```toml
serverAddr = "203.0.113.10"
serverPort = 7000
auth.method = "token"
auth.token = "replace-with-strong-random-token"

[[proxies]]
name = "keyway"
type = "tcp"
localIP = "127.0.0.1"
localPort = 1314
remotePort = 1314
```

### Step 3: On the VPS (`Caddyfile`)
Caddy automatically provisions and renews Let's Encrypt HTTPS certificates and forwards WebSocket upgrades and `X-Forwarded-*` headers:
```caddyfile
gateway.example.com {
    reverse_proxy 127.0.0.1:1314
}
```

### Step 4: Configure Keyway Origin & Trusted Proxy
On the home server, configure:
```bash
KEYWAY_PUBLIC_ORIGIN="https://gateway.example.com"
KEYWAY_TRUSTED_PROXY="127.0.0.1/32"
```

---

## 6. Post-Networking Verification Checklist

Run these checks after enabling any option above:

```bash
# 1. Local gateway health
curl -fsS http://127.0.0.1:1314/_/healthz && echo ""

# 2. External HTTPS health & redirect check
curl -fsS https://gateway.example.com/_/healthz && echo ""

# 3. Protected service returns 302 -> /_/auth/login?next=/p/<slug>/ from public origin
curl -sI https://gateway.example.com/p/<slug>/ | grep -iE '^(HTTP/|location:)'

# 4. Run doctor to confirm origin & proxy configuration
keyway doctor --json
```

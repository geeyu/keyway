# Keyway

[English](README.md) | **简体中文**

**单二进制、零外部依赖的个人认证反向代理网关，内置 iOS 26 Liquid Glass Web 控制台与纯 Go SQLite 持久化。**

只需把一个约 20 MB 的静态编译 Go 二进制放到家庭服务器、NAS 或 VPS 上，即可将 Jupyter、Grafana、code-server、本地开发预览、静态 HTML 报告与各类管理面板统一收口到同一个入口——自带 4 级访问策略、强制 TOTP 两步验证 + FaceID/TouchID Passkey、自建 Web Push 推送通知、无壳临时访客分享链接、按服务独立的手机 PWA，以及开箱即用的私有 ngrok（`keyway expose`）。

---

## 核心特性

- **单二进制约 20 MB、零外部依赖**：静态编译 Go 二进制内置 React + Tailwind 打造的 iOS 26 Liquid Glass Web UI 与纯 Go SQLite WAL（`keyway.db`，`0600` 权限），无需 Redis、Nginx、PostgreSQL 或外部 CDN。
- **零重启实时热同步**：CLI 执行 `service add`、`passwd`、`2fa-reset`、`share create`、`token create` 后，运行中的守护进程通过 SQLite `PRAGMA data_version` 在 **2 秒内**自动生效。
- **4 级访问策略（`--access`）**：
  - `private`（默认）— 全网均需本人登录；
  - `lan` — 局域网与组网 IP（`10.0.0.0/8`、`172.16.0.0/12`、`192.168.0.0/16`、`100.64.0.0/10`）免登直达，公网访问需登录；
  - `lan_only` — 仅限局域网/组网免登直达，公网访问直接拒绝（`403`）；
  - `public` — HTTP 免登开放（WebSocket 升级仍强制要求会话或作用域 Access Token）。
- **纵深身份认证**：密码 + 强制 TOTP 两步验证 + WebAuthn **Passkey（FaceID / TouchID）**；改密或重置 2FA 立即吊销全部旧会话；非浏览器客户端使用作用域受限的 Access Token（`Authorization: Bearer kw_<token>` 或 `?token=kw_<token>`），严格隔离控制台管理接口。
- **无壳临时访客分享（`/s/<token>`）**：可设定有效期与最大访问次数，支持只分享整个服务，或**精确锁定单个文件/子目录**（`--path /2026-q1/report.html`），不暴露网关外壳与其他服务。
- **移动端优先的 PWA 与系统推送**：
  - 统一工作台外壳，支持持久导航与多应用 Keep-Alive 无缝切换；
  - 支持将网关或任意单个服务（`/app/<slug>`）独立添加到手机主屏幕，拥有独立图标与全屏体验；
  - 内置 **Web Push 系统推送**（自建 Bark 替代），支持 `keyway notify`、`keyway remote notify` 或 `POST /api/push/notify` 触发。
- **同一二进制 = 服务端 + 电脑端客户端**：在主力 Mac / 笔记本上安装同一个 `keyway` 二进制，即可免手写 SSH 远程管理网关（`keyway remote ...`），并一键把本机开发端口穿透出去（`keyway expose 5173 --share 1h`），`Ctrl+C` 自动拆除临时路由。

---

## 安装方式（三选一）

### 1. 一键安装脚本（Linux / macOS 推荐）

```bash
curl -fsSL https://raw.githubusercontent.com/geeyu/keyway/main/scripts/install.sh | bash
```

脚本自动识别系统与架构（`linux`/`darwin` + `amd64`/`arm64`），拉取对应 GitHub Release 压缩包，严格校验 `SHA256SUMS.txt` 后原子安装至 `~/.local/bin/keyway`（支持通过 `KEYWAY_INSTALL_DIR` 或 `KEYWAY_VERSION` 覆盖）。

安装后台守护进程（Linux systemd 用户服务 / macOS launchd）或前台运行：

```bash
keyway daemon install          # 安装并启动后台常驻服务
# 或前台测试运行：
keyway serve --port 1314 --title "Keyway"
```

首次启动打开浏览器访问 `http://<主机IP>:1314/setup` 设置账号密码并扫码绑定 TOTP（推荐），或在终端执行 `keyway init` 完成初始化。

> **Linux 无桌面服务器提示**：执行一次 `loginctl enable-linger "$USER"`，可确保退出 SSH 后用户级 systemd 服务保持常驻并在重启后自启。

### 2. Docker Compose（Linux / NAS）

```bash
git clone https://github.com/geeyu/keyway.git
cd keyway
docker compose up -d
```

默认 [docker-compose.yml](docker-compose.yml) 采用 `network_mode: host`，便于直接代理宿主机 `127.0.0.1` 上的服务并扫描本机端口，数据持久化到 `./data:/app/data`。若在 macOS Docker Desktop 或隔离桥接网络下运行，可改用文件中注释给出的 bridge 模式配置，并将后端地址设为 `host.docker.internal`。

### 3. 从源码构建

需要 **Go 1.26+**（仅修改 `web/` 前端代码时才需要 **Node.js 22+ / pnpm 10+**）：

```bash
git clone https://github.com/geeyu/keyway.git
cd keyway
make build        # 使用仓库内置的前端产物编译单二进制
# 如需同时重新编译前端 + Go 二进制：
make build-all
```

---

## 同一二进制 = 服务端 + 客户端

### 服务端常用命令

```bash
keyway serve [--port 1314] [--data-dir ~/.local/share/keyway] [--title "Keyway"] \
             [--public-origin https://gateway.example.com] [--trusted-proxy 127.0.0.1/32]
keyway daemon <install|status|restart|logs|uninstall>
keyway doctor [--json]                           # 环境、SQLite、端口与反代健康诊断
keyway ports [--json]                            # 自动扫描本机活跃监听 TCP 端口
keyway service <list|add|update|rm> [flags]      # 管理代理服务（2 秒内自动热同步）
keyway share <list|create|revoke> [flags]        # 管理无壳临时访客分享链接（/s/<token>）
keyway token <list|create|revoke> [flags]        # 管理非浏览器 / WebSocket / 推送作用域令牌
keyway notify --title "任务完成" --body "点击查看"  # 向全部已订阅设备推送通知
keyway upgrade [--check] [--version vX.Y.Z]      # 一键自升级（自动备份 + SHA-256 + 原子替换）
keyway passwd / keyway 2fa-reset                 # 应急重置密码或两步验证
```

### 主力电脑 / macOS 客户端命令（`remote` + 私有 ngrok `expose`）

在日常使用的笔记本上安装同一个 `keyway` 二进制，配对一次即可全局使用：

```bash
# 初始化远端配置（写入 ~/.config/keyway/remote.json，权限 0600）
keyway remote init --ssh <gateway-host> --bin ~/.local/bin/keyway \
  --public https://gateway.example.com --lan http://100.64.0.5:1314

# 远程运维网关（无需手写 SSH 命令）
keyway remote status
keyway remote ports
keyway remote ls
keyway remote add --name "Docs" --port 8080 --path /docs --access lan
keyway remote share create --service docs --path /report.html --ttl 2h --max-uses 5
keyway remote notify --title "构建通过" --body "点击预览" --url "/app/docs"
keyway remote upgrade

# 私有 ngrok：一键把本机开发端口穿透到网关（Ctrl+C 自动拆除临时路由）
keyway expose 5173 --path /demo --share 1h       # 仅本人 + 自动生成 1 小时访客链接
keyway expose 3000 --path /dev --access lan      # 局域网/组网免登，公网需登录
keyway expose 8080 --path /pub --access public   # 公开 HTTP 预览
```

---

## 无公网 IP 组网方案对比

无需家庭宽带公网 IP 即可随时随地安全访问。按所在网络环境与分享需求任选其一：

| 方案 | 需要公网 IP？ | 需要自购域名？ | 可信 HTTPS？ | iOS Passkey & Web Push | 外部访客分享（`/s/<token>`） | 适用场景 |
| --- | --- | --- | --- | --- | --- | --- |
| **Tailscale Serve**（推荐默认） | 否 | 否（`*.ts.net`） | **是（免费）** | **完整支持** | 仅组网内（或开 Funnel） | 零配置可信 HTTPS 个人网关首选 |
| **节点小宝（NodeBaby）** | 否 | 否（`100.64.x.x`） | 否（HTTP） | 需前置 HTTPS | 仅组网内 | 中国大陆最省心的零配置异地组网 |
| **Cloudflare Tunnel**（`cloudflared`） | 否 | 是 | **是（免费）** | **完整支持** | **最佳** | 需要对外发 `/s/<token>` 报告/预览链接 |
| **VPS + frp / Caddy** | VPS 自带 | 是 | **是（自动证书）** | **完整支持** | **完整支持** | 中国大陆低延迟自定义域名方案 |

> **HTTP 与 HTTPS 能力提示**：通过局域网或节点小宝的纯 HTTP 地址（如 `http://100.64.0.5:1314`）可直接完成登录、TOTP 验证、服务代理及 `lan` / `lan_only` 免登识别（Keyway 原生识别 `100.64.0.0/10` 组网段）。但浏览器与 iOS 强制要求**受信任的有效 HTTPS**（如 Tailscale Serve `*.ts.net`、Cloudflare Tunnel 或 Caddy）才能启用 **WebAuthn Passkey（FaceID/TouchID）** 与 **iOS 主屏幕 Web Push 系统通知**。网关前有反代终结 TLS 时，请配置 `KEYWAY_PUBLIC_ORIGIN`（如 `https://gateway.example.com`）与精确的 `KEYWAY_TRUSTED_PROXY`（如 `127.0.0.1/32`）。

四种方案的完整可复制配置见 [skills/keyway/references/networking.md](skills/keyway/references/networking.md)。

---

## 配套 AI Agent Skill

仓库内置完整的 Agent Skill **[skills/keyway/SKILL.md](skills/keyway/SKILL.md)** 及三份操作参考手册：

- [skills/keyway/SKILL.md](skills/keyway/SKILL.md) — 端到端决策树（`keyway doctor` → 安装 → 初始化 → 无公网 IP 组网 → 自动发现并挂载服务 → 手机 PWA → 升级恢复）
- [skills/keyway/references/networking.md](skills/keyway/references/networking.md) — Tailscale Serve、节点小宝、Cloudflare Tunnel、frp+Caddy 实操配置
- [skills/keyway/references/client-and-mobile.md](skills/keyway/references/client-and-mobile.md) — 服务参数、`remote` / `expose`、单页分享、移动端 PWA 与推送
- [skills/keyway/references/ops-and-upgrade.md](skills/keyway/references/ops-and-upgrade.md) — `doctor`、`daemon`、`upgrade`、令牌、SQLite 备份恢复与排障清单

将 **Claude Code**、**Codex**、**Antigravity** 或 **Paseo** 指向 `skills/keyway/SKILL.md`，只需说一句 *“帮我在这台服务器上部署 Keyway、配好 Tailscale Serve 并把本机运行的服务挂上去”*，Agent 即可自动完成预检、安装、端口扫描与验收。

---

## 升级与安全架构

### 升级方式
- **服务端自升级**：执行 `keyway upgrade`（或重新运行 `scripts/install.sh`）——自动校验 `SHA256SUMS.txt`、原子替换二进制并重启托管守护进程。
- **电脑端远程升级**：执行 `keyway remote upgrade`。
- **Docker 升级**：`git pull --ff-only && docker compose build --pull && docker compose up -d`。

### 安全架构要点
- **单一数据事实源**：账号、服务、令牌、分享链接、会话、配置与审计日志全部持久化在 `<data-dir>/keyway.db`（SQLite WAL，`0600` 权限）。
- **SSRF 与自环防护**：后端仅允许回环、RFC1918 私网与 RFC6598 组网段（`100.64.0.0/10`），拨号期二次校验防 DNS rebinding，封禁云元数据（`169.254.0.0/16`、`fe80::/10`）与网关自身端口自环。
- **严格协议边界**：WebSocket 永不免登录；出站请求一律剥离所有网关 Cookie（`kw_*`）；Access Token 无法访问控制台 `/api/*` 管理接口（仅限被授权的代理流量与 `POST /api/push/notify`）；写操作受同源 CSRF 校验保护。
- **CI 门禁守卫**：每次提交与 PR 自动运行 `go vet`、`go test -race`、`pnpm typecheck`、跨平台编译验证以及 `node scripts/check-redaction.mjs --files-only` 脱敏守卫。

---

## 开源协议

[MIT](LICENSE) © 2026 geeyu

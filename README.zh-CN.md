# Keyway

[English](README.md) | **简体中文**

**单二进制、零外部依赖的个人认证反向代理网关——三层隔离路由、四轴解耦分享（`/s/<key>/`）、原生静态托管、内置 Liquid Glass PWA 控制台与纯 Go SQLite WAL 持久化。**

只需把一个约 20 MB 的静态编译 Go 二进制放到家庭服务器、NAS 或 VPS 上，即可将 Jupyter、Grafana、Open WebUI、code-server、本地开发预览、静态 HTML 报告与各类管理面板统一收口到同一个入口——自带 4 档访问策略、强制 TOTP 两步验证 + FaceID/TouchID Passkey、自建 Web Push 推送通知、完全解耦的对外代理分享、按服务独立的手机 PWA，以及开箱即用的私有 ngrok（`keyway expose`）。

---

## 三层隔离路由与核心特性

Keyway 将 URL 空间清晰划分为三个互不冲突的平面，彻底消除控制台、被代理应用与对外分享之间的路径及 Cookie 冲突：

| 路由平面 | 路径前缀 | 职责定位 |
| --- | --- | --- |
| **系统控制面** | `/_/*` | 控制台 SPA（`/_/`）、认证与两步验证（`/_/auth/*`）、管理 API（`/_/api/*`）、单服务 PWA 壳（`/_/app/<slug>`）、健康探活（`/_/healthz`） |
| **常驻服务层** | `/p/<slug>/*` | 长期挂载的反向代理服务与零进程原生静态站点（`--static`），受 4 档访问策略保护 |
| **独立分享层** | `/s/<key>/*` | 任意内网链接、本地文件/目录、本机端口或应用子路径的独立代理/静态直出，**绝不污染常驻应用列表** |

### 核心能力一览

- **单二进制约 20 MB、零外部依赖**：静态编译 Go 二进制（`CGO_ENABLED=0`）内置 React + Tailwind Liquid Glass 控制台与纯 Go SQLite WAL（`keyway.db`，`0600` 权限，读写双连接池 + `_txlock=immediate`），无需 Redis、Nginx、PostgreSQL 或任何外部 CDN。
- **多进程零重启热同步**：CLI 执行 `service add`、`share`、`passwd`、`2fa-reset`、`token create` 后，运行中的守护进程通过 SQLite `PRAGMA data_version` 在 **2 秒内**无锁切换生效。
- **4 档服务访问策略（`--access`）**：
  - `private`（默认）— 全网均需本人登录；
  - `lan` — 局域网与组网 IP（`10.0.0.0/8`、`172.16.0.0/12`、`192.168.0.0/16`、`100.64.0.0/10`）免登直达，公网访问需登录；
  - `lan_only` — 仅限局域网/组网免登直达，公网访问一律 `403`（含 `root_paths` 与公网分享硬隔离）；
  - `public` — HTTP 免登开放（公网 WebSocket 升级仍强制要求会话或作用域 Access Token）。
- **零进程原生静态托管（`--static`）**：直接由 Go 原生只读托管本地目录或单 HTML 文件（`scheme=static`），无需再起 `nginx` 或 `python -m http.server`。
- **四轴正交解耦分享（`keyway share` → `/s/<key>/`）**：
  - **多态目标**：直接分享任意内网 URL（`http://127.0.0.1:8899/...`）、本地文件/目录（`./report/`）、本机端口（`:5173`）或已挂载应用子路径（`reports/q4/`）；地址栏停留在 `/s/<key>/`，Cookie 严控 `Path=/s/<key>/` 零互踩。
  - **四轴正交**：**网络范围**（`--public` / `--lan`）× **准入门禁**（`--slug` 自定义短名 / 高熵密链 `kws_...` / `--passcode auto` 口令）× **生命周期**（`--ttl 15m/24h/7d/30d`、`--permanent` 永久、`--max-uses`/`--once` 阅后即焚）× **操作权限**（`--readonly` 默认只读 / `--writable` 可交互写 / `--realtime` 含 WS）。
- **纵深安全防线**：密码 + 强制 TOTP 2FA + WebAuthn **Passkey（FaceID / TouchID）**、改密/重置 2FA 同事务原子吊销全部设备会话、拨号期二次校验防 DNS Rebinding/SSRF、出站自动剥离全部网关 Cookie 与 `kw_*` 令牌。
- **移动端优先 PWA 与系统推送**：桌面/手机双端 Keep-Alive 工作台、任意单服务独立安装到主屏幕（`/_/app/<slug>`），内置自建 **Web Push 通知**（支持 `keyway notify`、`keyway remote notify` 或 `POST /_/api/push/notify`）。
- **同一二进制 = 服务端 + 电脑客户端**：在日常笔记本上装同一个 `keyway` 二进制，即可免手写 SSH 远程运维网关（`keyway remote ...`），并一键穿透本机开发端口（`keyway expose 5173 --share 1h`），`Ctrl+C` 自动清理临时路由。

---

## 3 分钟快速安装（三选一）

### 1. 一键安装脚本（Linux / macOS 推荐）

```bash
curl -fsSL https://raw.githubusercontent.com/geeyu/keyway/main/scripts/install.sh | bash
```

自动识别系统与架构（`linux`/`darwin` + `amd64`/`arm64`），下载对应 GitHub Release 压缩包，严格校验 `SHA256SUMS.txt` 后原子安装到 `~/.local/bin/keyway`（可通过 `KEYWAY_INSTALL_DIR` 或 `KEYWAY_VERSION` 覆盖）。

安装后台守护进程（Linux `systemd --user` / macOS `launchd`）或前台运行：

```bash
keyway daemon install          # 安装并启动后台常驻服务
# 或前台测试运行：
keyway serve --port 1314 --title "Keyway"
```

首次启动打开浏览器访问 `http://<主机IP>:1314/_/auth/setup` 设置账号密码并扫码绑定 TOTP（推荐），或在终端执行 `keyway init` 完成初始化，随后自检：

```bash
curl -fsS http://127.0.0.1:1314/_/healthz && echo ""
keyway doctor
```

> **Linux 无桌面服务器提示**：执行一次 `loginctl enable-linger "$USER"`，确保退出 SSH 后用户级 systemd 服务保持常驻并在重启后自启。

### 2. Docker Compose（Linux / NAS）

```bash
git clone https://github.com/geeyu/keyway.git
cd keyway
docker compose up -d
```

默认 [docker-compose.yml](docker-compose.yml) 采用 `network_mode: host`，便于直接代理宿主机 `127.0.0.1` 服务并自动扫描端口，数据持久化至 `./data:/app/data`（容器健康检查对接 `/_/healthz`）。若在 macOS Docker Desktop 或桥接网络下运行，改用文件中注释的 bridge 配置并将后端指向 `host.docker.internal`。

### 3. 从源码编译

需要 **Go 1.26+**（仅修改 `web/` 前端源码时才需要 **Node.js 22+ / pnpm 10+**）：

```bash
git clone https://github.com/geeyu/keyway.git
cd keyway
make build        # 直接使用仓库已内置的前端产物编译单二进制
# 如需同时重新编译前端 + Go 二进制：
make build-all
install -m 0755 ./keyway "$HOME/.local/bin/keyway"
```

---

## 日常命令速查

### 服务端管理与挂载

```bash
keyway serve [--port 1314] [--data-dir ~/.local/share/keyway] [--title "Keyway"] \
             [--public-origin https://gateway.example.com] [--trusted-proxy 127.0.0.1/32]
keyway daemon <install|status|restart|logs|uninstall>
keyway doctor [--json]                           # 二进制、SQLite、/_/healthz、守护进程与网络诊断
keyway ports [--json]                            # 自动发现本机活跃监听 TCP 端口

# 挂载反向代理或零进程静态目录（2 秒内自动热同步）
keyway service add --name "Jupyter" --port 8888 --path /jupyter --access lan --category "开发工具"
keyway service add --name "Docs" --static /var/www/docs --path /docs --access private
keyway service <list|update|rm> [flags]

# 访问令牌、系统推送、自升级与应急找回
keyway token <list|create|revoke> [flags]
keyway notify --title "任务完成" --body "点击查看" --url "/_/"
keyway upgrade [--check] [--version vX.Y.Z]
keyway passwd / keyway 2fa-reset
```

### 原生解耦分享（`keyway share` → `/s/<key>/`）

```bash
# 智能识别目标（内网 URL / 本地文件或目录 / 本机端口 / 已挂载应用子路径）
keyway share ./showcase/                                    # 本地目录 -> 7 天只读密链
keyway share ./summary.html --slug summary --permanent      # 本地单文件 -> 永久短链 /s/summary/
keyway share http://127.0.0.1:8899/report/                  # 内网 URL 直连代理（不建假 Service）
keyway share ./plan/ --slug q3-plan --passcode auto         # 口令保护（自动生成 6 位口令）
keyway share :5173 --lan --ttl 24h --writable               # 仅限内网可交互分享（公网硬 403）
keyway share ./incident.html --once                         # 阅后即焚（1 小时 + 限 1 次访问）
keyway share reports/q4-review/ --ttl 7d                    # 已挂载服务指定子路径分享

# 生命周期管理与无损验活
keyway share list   [--service <id|slug>] [--json]
keyway share check  <id | url | slug | token> [--json]      # 无损状态检查（不消耗 max_uses）
keyway share verify <share-url> [--passcode <code>] [subpath ...]
keyway share revoke <id | slug>
keyway share clean                                          # 一键清理已过期与已耗尽记录
```

### 电脑端远程控制（`remote` + 私有 ngrok `expose`）

在日常使用的 Mac / 笔记本上安装同一个 `keyway` 二进制，配对一次即可免手写 SSH 运维：

```bash
keyway remote init --ssh <gateway-host> --bin ~/.local/bin/keyway \
  --public https://gateway.example.com --lan http://100.64.0.5:1314

keyway remote status
keyway remote ports
keyway remote ls
keyway remote add --name "Docs" --port 8080 --path /docs --access lan
keyway remote share docs/report.html --ttl 2h --max-uses 5
keyway remote notify --title "构建通过" --body "点击预览" --url "/_/app/docs"
keyway remote upgrade

# 私有 ngrok：一键穿透本机开发端口（Ctrl+C 自动拆除临时路由）
keyway expose 5173 --path /demo --share 1h
keyway expose 3000 --path /dev --access lan
keyway expose 8080 --path /pub --access public
```

---

## 无公网 IP 组网方案对比

无需家庭宽带公网 IP 即可随时随地安全访问，按网络环境与对外分享需求任选其一：

| 方案 | 需要公网 IP？ | 需要自购域名？ | 可信 HTTPS？ | iOS Passkey & Web Push | 外部访客分享（`/s/<key>/`） | 适用场景 |
| --- | --- | --- | --- | --- | --- | --- |
| **Tailscale Serve**（推荐默认） | 否 | 否（`*.ts.net`） | **是（免费）** | **完整支持** | 仅组网内（或开 Funnel） | 零配置可信 HTTPS 个人网关首选 |
| **节点小宝（NodeBaby）** | 否 | 否（`100.64.x.x`） | 否（HTTP） | 需前置 HTTPS | 仅组网内 | 中国大陆最省心的零配置异地组网 |
| **Cloudflare Tunnel**（`cloudflared`） | 否 | 是 | **是（免费）** | **完整支持** | **最佳** | 需要对外发 `/s/<key>/` 报告/预览链接 |
| **VPS + frp / Caddy** | VPS 自带 | 是 | **是（自动证书）** | **完整支持** | **完整支持** | 中国大陆低延迟自定义域名方案 |

> **HTTP 与 HTTPS 能力提示**：通过局域网或节点小宝的纯 HTTP 地址（如 `http://100.64.0.5:1314`）可直接登录、2FA、代理及享受 `lan`/`lan_only` 免登（原生信任 `100.64.0.0/10` 组网段）。但浏览器与 iOS 强制要求**受信任的有效 HTTPS**才能启用 **WebAuthn Passkey（FaceID/TouchID）** 与 **iOS 主屏幕 Web Push**。前置反代终结 TLS 时请配置 `KEYWAY_PUBLIC_ORIGIN` 与精确的 `KEYWAY_TRUSTED_PROXY`（如 `127.0.0.1/32`）。

四种方案完整可复制配置见 [skills/keyway/references/networking.md](skills/keyway/references/networking.md)。

---

## 仓库配套脚本、模板与 AI Agent Skill

本仓库已内置完整的安装脚本、运维模板、质量守卫和 AI Agent Skill，克隆后即可完整复现：

### 脚本工具与部署模板

| 文件 | 用途说明 | 使用方式 |
| --- | --- | --- |
| [scripts/install.sh](scripts/install.sh) | Linux/macOS 一键安装脚本（校验 SHA-256 + 原子替换） | `curl -fsSL https://raw.githubusercontent.com/geeyu/keyway/main/scripts/install.sh \| bash` |
| [scripts/check-redaction.mjs](scripts/check-redaction.mjs) | 开源隐私与密钥脱敏守卫脚本（CI 与提交前自动拦截私密泄漏） | `node scripts/check-redaction.mjs --files-only` |
| [Makefile](Makefile) | 标准构建、全量并发单测、格式校验与前后端联合构建入口 | `make build`、`make build-all`、`make check` |
| [Dockerfile](Dockerfile) 与 [docker-compose.yml](docker-compose.yml) | 多阶段轻量 Alpine 镜像与 host/bridge 编排（含 `/_/healthz` 探活） | `docker compose up -d` |
| [deploy/keyway.service.example](deploy/keyway.service.example) | Linux `systemd --user` 参考配置（推荐直接运行 `keyway daemon install`） | `cp deploy/keyway.service.example ~/.config/systemd/user/keyway.service` |
| [deploy/com.keyway.plist.example](deploy/com.keyway.plist.example) | macOS `launchd` LaunchAgent 参考配置 | `~/Library/LaunchAgents/com.keyway.gateway.plist` |

### 仓库自带 AI Agent Skill（`skills/keyway/`）

仓库内置结构化 Agent Skill **[skills/keyway/](skills/keyway/)**（及工作区自动发现镜像 [.agents/skills/keyway/SKILL.md](.agents/skills/keyway/SKILL.md)）：

- [skills/keyway/SKILL.md](skills/keyway/SKILL.md) — 端到端决策树（`doctor` → 安装 → 初始化 → 无公网 IP 组网 → 自动发现并挂载服务 → 解耦分享 → 手机 PWA → 升级恢复）
- [skills/keyway/references/networking.md](skills/keyway/references/networking.md) — Tailscale Serve、节点小宝、Cloudflare Tunnel、frp+Caddy 实操配置
- [skills/keyway/references/client-and-mobile.md](skills/keyway/references/client-and-mobile.md) — 服务参数、`--static`、`remote`/`expose`、`keyway share`、移动端 PWA 与推送
- [skills/keyway/references/ops-and-upgrade.md](skills/keyway/references/ops-and-upgrade.md) — `doctor`、`daemon`、`upgrade`、访问令牌、SQLite 在线备份恢复与排障清单

**一键安装到你的 AI 编程工具（Claude Code / Codex / Antigravity / Cursor / Paseo）：**

```bash
# 方式一：通过 skills CLI 一键安装
npx skills add geeyu/keyway

# 方式二：克隆仓库后复制到本地共享技能目录
git clone https://github.com/geeyu/keyway.git
mkdir -p ~/.agents/skills && cp -R keyway/skills/keyway ~/.agents/skills/keyway
# （如使用 Claude Code，也可同步复制到 ~/.claude/skills/keyway）
```

安装完成后，只需对 Agent 说一句：*“帮我在这台服务器上部署 Keyway、配好 Tailscale Serve，并把本机运行的服务挂上去”*，即可自动完成全链路部署与验收。

---

## 架构与设计文档导航

- **[CHANGELOG.md](CHANGELOG.md)** — 版本变更日志、`v2.0.0` 核心亮点及完整 **v1.2.x → v2.0.0 升级与回滚指南**
- **[ARCHITECTURE.md](ARCHITECTURE.md)** — 三层路由数据流、DDD 限界上下文、单向依赖 DAG、SQLite v7 读写分离与全表索引清单、纵深安全模型
- **[DESIGN.md](DESIGN.md)** — W3C DTCG 设计令牌体系、排版密度、视觉方向与无障碍底线
- **[AGENTS.md](AGENTS.md)** — 仓库目录映射、工程硬不变量与提交前必跑门禁

---

## 升级与从 v1.2.x 迁移到 v2.0.0

- **服务端自升级（v2.0+）**：`keyway upgrade`（或重跑 `scripts/install.sh`）——自动创建升级前 SQLite 备份、校验 `SHA256SUMS.txt`、原子替换二进制并重启守护进程。
- **电脑端远程升级（v2.0+）**：`keyway remote upgrade`。
- **Docker 升级**：`git pull --ff-only && docker compose build --pull && docker compose up -d`。

### 从 v1.2.x 升级到 v2.0.0 迁移指南

> **重要提示**：`v1.2.x` 的旧版 `keyway upgrade` 重启后会探测旧路径 `/healthz`，而 `v2.0.0` 已将健康探活迁至 **`/_/healthz`**，因此在 `v1.2.x` 上直接运行 `keyway upgrade` 会触发自动回滚。跨大版本升级请使用以下任一方式（升到 `v2.0.0` 之后，后续 `v2.x` 均可直接运行 `keyway upgrade`）：

```bash
# 方式一（推荐）：在网关服务器执行（自动备份 DB + 校验 SHA-256 + 用新版重启验证 /_/healthz）
keyway upgrade --no-restart && keyway daemon restart

# 方式二：重跑一键安装脚本后重启
curl -fsSL https://raw.githubusercontent.com/geeyu/keyway/main/scripts/install.sh | bash && keyway daemon restart

# 方式三：从笔记本通过 keyway remote 远程跨版本升级
keyway remote upgrade --no-restart && ssh <gateway-host> '~/.local/bin/keyway daemon restart'
keyway upgrade   # 同步升级笔记本本地客户端
```

- **数据库自动无损迁移（Schema v5 → v7）**：`v2.0.0` 首次启动前会自动通过 `VACUUM INTO` 生成 `<data-dir>/keyway.db.pre-v7.bak`（`0600`），并自动完成 `share_links` 四轴结构升级（v6）与审计日志固定宽度时间戳索引优化（v7）；账号、密码、TOTP、Passkey、服务列表、Access Token、配置与推送订阅 **100% 保留**，历史 `/s/<token>` 分享链接继续有效。
- **路径变更对照与升级后检查清单**：
  - 常驻服务 `/p/<slug>/` 与 `root_paths` **保持不变**；`GET /` 会自动 `302` 跳转至控制台 `/_/`。
  - **需同步修改外部集成**：外部监控/反代探活 `/healthz` → **`/_/healthz`**；外部脚本推送接口 `POST /api/push/notify`（及所有管理 API `/api/*`）→ **`POST /_/api/push/notify`**（`/_/api/*`）；旧版固定到手机主屏幕的单服务 PWA `/app/<slug>` 请在控制台重新添加为 **`/_/app/<slug>`**。
  - **完整迁移与安全回滚步骤**（恢复 `keyway.db.pre-v7.bak` 并重装 `KEYWAY_VERSION=v1.2.0`）见 [CHANGELOG.md](CHANGELOG.md#upgrading-from-v12x-to-v200)。

### CI 守卫

每次提交与 PR 自动执行 `gofmt`、`go vet`、`go test -race`、三平台交叉编译验证（`linux/amd64`、`darwin/arm64`、`windows/amd64`）、`pnpm typecheck` 与 `node scripts/check-redaction.mjs --files-only`。

## 开源协议

[MIT](LICENSE) © 2026 geeyu

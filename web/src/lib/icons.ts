import {
  Activity,
  BarChart3,
  BookOpen,
  Bookmark,
  Bot,
  Box,
  BrainCircuit,
  Bug,
  CalendarDays,
  Camera,
  Cloud,
  Code2,
  Cpu,
  Database,
  Download,
  FileBarChart2,
  FileText,
  FolderOpen,
  GitBranch,
  Globe,
  HardDrive,
  Home,
  Image,
  Kanban,
  KeyRound,
  Layers,
  Link2,
  Lock,
  Mail,
  MessageSquare,
  Mic,
  Music,
  Network,
  Package,
  Palette,
  PlayCircle,
  Rocket,
  Rss,
  ScrollText,
  Search,
  Server,
  Shapes,
  Share2,
  Shield,
  Sparkles,
  Terminal,
  Webhook,
  Wifi,
  Workflow,
  Wrench,
  type LucideIcon
} from 'lucide-react';
import type { AccessMode, Service } from './types';

/**
 * 10-Tone Apple Liquid Glass (液态玻璃) Optical Material Palette.
 * Lighter, translucent sunlit mineral crystal — airy and luminous without ever turning neon-candy or heavy charcoal.
 */
export type GlassTone =
  | 'obsidian' // 烟银冷蓝（半透明冷钛银蓝玻璃）
  | 'sapphire' // 晴空琉璃（通透天青琉璃蓝玻璃）
  | 'steel'    // 冰川雾蓝（轻盈冷雾冰晶玻璃）
  | 'indigo'   // 暮岚鸢尾（柔雾紫蓝鸢尾玻璃）
  | 'violet'   // 烟紫水晶（低饱和薰衣草烟紫晶石）
  | 'emerald'  // 青玉海雾（海玻璃翡翠青玉）
  | 'teal'     // 峡湾海青（澄净海蓝碧波玻璃）
  | 'rose'     // 蔷薇粉晶（烟熏玫瑰石英玻璃）
  | 'amber'    // 琥珀香槟（暖阳香槟蜂蜜玻璃）
  | 'slate';   // 钛银云雾（阳极磨砂钛银透明玻璃）

export type IconCategoryKey = 'all' | 'ai' | 'dev' | 'ops' | 'collab' | 'storage' | 'media';

export const ICON_CATEGORIES: Array<{ key: IconCategoryKey; label: string }> = [
  { key: 'all', label: '全部' },
  { key: 'ai', label: 'AI 智能' },
  { key: 'dev', label: '研发' },
  { key: 'ops', label: '运维' },
  { key: 'collab', label: '协作' },
  { key: 'storage', label: '存储' },
  { key: 'media', label: '影音家居' }
];

export interface VectorPreset {
  key: string;
  label: string;
  examples: string;
  category: Exclude<IconCategoryKey, 'all'>;
  Icon: LucideIcon;
  tone: GlassTone;
}

/**
 * Curated 48-icon Smoked Mineral Optical Glass Application Catalog.
 * Covers major self-hosted AI, developer, DevOps, productivity, NAS/storage, and media/homelab apps.
 */
export const VECTOR_PRESETS: VectorPreset[] = [
  // AI & Agents (8)
  { key: 'ai', label: 'AI / 大模型', examples: 'Open WebUI · Dify · Ollama · LobeChat', category: 'ai', Icon: Sparkles, tone: 'violet' },
  { key: 'bot', label: '机器人 / Agent', examples: 'Open WebUI · Telegram · Chat Bot', category: 'ai', Icon: Bot, tone: 'indigo' },
  { key: 'brain', label: '知识库 / RAG', examples: 'FastGPT · RAGFlow · AnythingLLM', category: 'ai', Icon: BrainCircuit, tone: 'steel' },
  { key: 'workflow', label: '自动化工作流', examples: 'n8n · Coze · Windmill · Activepieces', category: 'ai', Icon: Workflow, tone: 'teal' },
  { key: 'jupyter', label: '实验 / 算力 GPU', examples: 'Jupyter · ComfyUI · vLLM · Stable Diffusion', category: 'ai', Icon: Cpu, tone: 'amber' },
  { key: 'webhook', label: '回调 / 事件总线', examples: 'Webhook · Event Bridge · Callback', category: 'ai', Icon: Webhook, tone: 'violet' },
  { key: 'search', label: '搜索引擎', examples: 'SearXNG · Perplexica · Meilisearch', category: 'ai', Icon: Search, tone: 'slate' },
  { key: 'mic', label: '语音 / TTS', examples: 'Whisper · Fish Speech · LiveKit', category: 'ai', Icon: Mic, tone: 'rose' },

  // Dev & Delivery (10)
  { key: 'code', label: '代码编辑器', examples: 'VS Code · code-server · OpenVSCode', category: 'dev', Icon: Code2, tone: 'sapphire' },
  { key: 'terminal', label: '终端 / 运维台', examples: 'ttyd · WebSSH · Cockpit · Shell', category: 'dev', Icon: Terminal, tone: 'obsidian' },
  { key: 'git', label: 'Git 代码仓', examples: 'Gitea · GitLab · Forgejo', category: 'dev', Icon: GitBranch, tone: 'violet' },
  { key: 'docker', label: '容器 / 集群', examples: 'Docker · Portainer · Dockge · K8s', category: 'dev', Icon: Box, tone: 'sapphire' },
  { key: 'deploy', label: '构建 / 发布台', examples: 'Jenkins · ArgoCD · Coolify · Dokploy', category: 'dev', Icon: Rocket, tone: 'steel' },
  { key: 'database', label: '数据库', examples: 'PostgreSQL · MySQL · Redis · NocoDB · Supabase', category: 'dev', Icon: Database, tone: 'indigo' },
  { key: 'api', label: 'API / 接口调试', examples: 'Swagger · Hoppscotch · Apifox · GraphQL', category: 'dev', Icon: Link2, tone: 'teal' },
  { key: 'bug', label: '测试 / 异常追踪', examples: 'Sentry · GlitchTip · Playwright', category: 'dev', Icon: Bug, tone: 'rose' },
  { key: 'package', label: '制品 / 镜像仓', examples: 'Harbor · Verdaccio · Nexus · Registry', category: 'dev', Icon: Package, tone: 'amber' },
  { key: 'layers', label: '网关 / 微服务', examples: 'Traefik · Caddy · Nginx Proxy Manager', category: 'dev', Icon: Layers, tone: 'slate' },

  // Ops & Monitoring (8)
  { key: 'server', label: '服务器 / 节点', examples: 'PM2 Server · Proxmox · Unraid · 1Panel', category: 'ops', Icon: Server, tone: 'emerald' },
  { key: 'pulse', label: '进程 / 心跳探活', examples: 'PM2 · Uptime Kuma · Beszel · Healthchecks', category: 'ops', Icon: Activity, tone: 'emerald' },
  { key: 'chart', label: '监控大盘 / BI', examples: 'Grafana · Prometheus · Metabase · Redash', category: 'ops', Icon: BarChart3, tone: 'teal' },
  { key: 'logs', label: '日志检索', examples: 'Loki · Dozzle · Kibana · SLS', category: 'ops', Icon: ScrollText, tone: 'slate' },
  { key: 'network', label: '组网 / 路由 VPN', examples: 'Tailscale · Headscale · OpenWrt · AdGuard', category: 'ops', Icon: Network, tone: 'steel' },
  { key: 'shield', label: '安全 / 防火墙', examples: 'Vaultwarden · Authelia · Authentik · CrowdSec', category: 'ops', Icon: Shield, tone: 'emerald' },
  { key: 'key', label: '凭据 / SSO 密钥', examples: 'Bitwarden · Infisical · Vault · KMS', category: 'ops', Icon: KeyRound, tone: 'amber' },
  { key: 'wrench', label: '运维工具箱', examples: 'IT-Tools · CyberChef · Cron 工具', category: 'ops', Icon: Wrench, tone: 'slate' },

  // Docs, Design & Collab (8)
  { key: 'reports', label: '报告 / 数据归档', examples: 'Report Hub · 交付报告 · 评测中心', category: 'collab', Icon: FileBarChart2, tone: 'indigo' },
  { key: 'doc', label: '文档 / 笔记', examples: 'Outline · SiYuan · Obsidian · Wiki.js · Memos', category: 'collab', Icon: FileText, tone: 'steel' },
  { key: 'design', label: '设计稿 / 画板', examples: 'Excalidraw · Penpot · Figma · Canvas', category: 'collab', Icon: Palette, tone: 'rose' },
  { key: 'kanban', label: '看板 / 项目任务', examples: 'Plane · Vikunja · Planka · Linear', category: 'collab', Icon: Kanban, tone: 'sapphire' },
  { key: 'chat', label: '即时聊天协作', examples: 'Element · Matrix · Mattermost · VoceChat', category: 'collab', Icon: MessageSquare, tone: 'emerald' },
  { key: 'mail', label: '邮件 / 推送通知', examples: 'Roundcube · Gotify · Ntfy · Bark', category: 'collab', Icon: Mail, tone: 'indigo' },
  { key: 'calendar', label: '日程 / 排期', examples: 'Cal.com · Radicale · Schedule', category: 'collab', Icon: CalendarDays, tone: 'rose' },
  { key: 'bookmark', label: '导航 / 书签收藏', examples: 'Homepage · Linkding · Karakeep · Hoarder', category: 'collab', Icon: Bookmark, tone: 'indigo' },

  // Storage, Sync & Downloads (6)
  { key: 'folder', label: '网盘 / 文件管理', examples: 'AList · OpenList · Cloudreve · Nextcloud', category: 'storage', Icon: FolderOpen, tone: 'amber' },
  { key: 'cloud', label: '对象存储 / 同步', examples: 'MinIO · Syncthing · Rclone · RustFS', category: 'storage', Icon: Cloud, tone: 'steel' },
  { key: 'download', label: '下载器 / BT·PT', examples: 'qBittorrent · Transmission · Aria2 · MoviePilot', category: 'storage', Icon: Download, tone: 'teal' },
  { key: 'backup', label: '备份 / 快照存储', examples: 'Duplicati · Restic · Kopia · Backrest', category: 'storage', Icon: HardDrive, tone: 'slate' },
  { key: 'share', label: '局域网快传', examples: 'PairDrop · Pingvin · LocalSend · Pastebin', category: 'storage', Icon: Share2, tone: 'sapphire' },
  { key: 'rss', label: 'RSS / 稍后阅读', examples: 'FreshRSS · Miniflux · RSSHub · Wallabag', category: 'storage', Icon: Rss, tone: 'rose' },

  // Media, Homelab & Games (8)
  { key: 'media', label: '影院 / 流媒体', examples: 'Emby · Jellyfin · Plex · Stremio', category: 'media', Icon: PlayCircle, tone: 'rose' },
  { key: 'photo', label: '相册 / 图库', examples: 'Immich · PhotoPrism · MT Photos · Lychee', category: 'media', Icon: Image, tone: 'sapphire' },
  { key: 'music', label: '音乐 / 有声书', examples: 'Navidrome · Audiobookshelf · XiaoMusic', category: 'media', Icon: Music, tone: 'violet' },
  { key: 'book', label: '电子书 / 漫画', examples: 'Calibre-Web · Kavita · Komga · Talebook', category: 'media', Icon: BookOpen, tone: 'amber' },
  { key: 'game', label: '游戏 / 益智', examples: 'EmulatorJS · RetroArch · RomM · Game', category: 'media', Icon: Shapes, tone: 'teal' },
  { key: 'home', label: '智能家居', examples: 'Home Assistant · HomeKit · Zigbee2MQTT', category: 'media', Icon: Home, tone: 'amber' },
  { key: 'camera', label: '监控 / 摄像头', examples: 'Frigate · Scrypted · go2rtc · NVR', category: 'media', Icon: Camera, tone: 'slate' },
  { key: 'globe', label: '通用 Web 应用', examples: '任意内网或自托管 Web 服务', category: 'media', Icon: Globe, tone: 'steel' }
];

const EXTRA_PRESETS: Record<string, { key: string; Icon: LucideIcon; tone: GlassTone }> = {
  video: { key: 'media', Icon: PlayCircle, tone: 'rose' },
  rocket: { key: 'deploy', Icon: Rocket, tone: 'steel' },
  pm2: { key: 'pulse', Icon: Activity, tone: 'emerald' }
};

export const VECTOR_PRESET_MAP = new Map<string, { key: string; Icon: LucideIcon; tone: GlassTone }>([
  ...VECTOR_PRESETS.map((v): [string, { key: string; Icon: LucideIcon; tone: GlassTone }] => [
    v.key,
    { key: v.key, Icon: v.Icon, tone: v.tone }
  ]),
  ...Object.entries(EXTRA_PRESETS)
]);

export function resolveServiceIconSpec(svc: Partial<Service>): { key: string; Icon: LucideIcon; tone: GlassTone } {
  const hay = `${svc?.id || ''} ${svc?.name || ''} ${svc?.path || ''} ${svc?.category || ''}`.toLowerCase();
  const has = (...words: string[]) => words.some((w) => hay.includes(w));

  const iconSpec = (svc?.icon || '').trim();
  if (iconSpec.startsWith('preset:')) {
    const key = iconSpec.slice('preset:'.length);
    if (key === 'photo' && has('design', '设计稿', '画板', 'canvas')) {
      return { key: 'design', Icon: Palette, tone: 'rose' };
    }
    const hit = VECTOR_PRESET_MAP.get(key);
    if (hit) return hit;
  }

  // Common flagship self-hosted apps
  if (has('pm2', '脉搏', 'uptime', 'kuma', 'beszel')) return { key: 'pulse', Icon: Activity, tone: 'emerald' };
  if (has('sso', '凭据', 'bitwarden', 'infisical', 'kms')) return { key: 'key', Icon: KeyRound, tone: 'amber' };
  if (has('shipit', '发布', 'deploy', 'argocd', 'coolify', 'dokploy', 'jenkins')) return { key: 'deploy', Icon: Rocket, tone: 'steel' };
  if (has('report-hub', 'reports', '报告中心', '报告')) return { key: 'reports', Icon: FileBarChart2, tone: 'indigo' };
  if (has('design', '设计稿', '画板', 'canvas', 'penpot', 'excalidraw', 'figma')) return { key: 'design', Icon: Palette, tone: 'rose' };
  if (has('bot', '回调', 'webhook')) return { key: 'bot', Icon: Bot, tone: 'violet' };
  if (has('游戏', 'game', 'emulator', 'retro', 'romm')) return { key: 'game', Icon: Shapes, tone: 'teal' };

  const inferred = inferServiceKey(svc);
  if (inferred) {
    const hit = VECTOR_PRESET_MAP.get(inferred);
    if (hit) return hit;
  }
  return { key: 'globe', Icon: Globe, tone: 'steel' };
}

export function resolveServiceIcon(svc: Partial<Service>): LucideIcon {
  return resolveServiceIconSpec(svc).Icon;
}

export function inferServiceKey(svc: Partial<Service>): string {
  const hay = `${svc?.name || ''} ${svc?.path || ''} ${svc?.category || ''}`.toLowerCase();
  if (!hay.trim()) return '';
  const has = (...words: string[]) => words.some((w) => hay.includes(w));

  if (has('design', '设计稿', '画板', 'canvas', 'excalidraw', 'penpot', 'figma')) return 'design';
  if (has('游戏', 'game', 'emulator', 'retro', 'romm')) return 'game';
  if (has('sso', '凭据', 'bitwarden', 'infisical', 'key', '密钥')) return 'key';
  if (has('shipit', '发布', 'deploy', 'jenkins', 'argocd', 'coolify', 'dokploy', 'ci/cd')) return 'deploy';
  if (has('report-hub', 'reports', '报告中心', '报告')) return 'reports';
  if (has('bot', '机器人')) return 'bot';
  if (has('n8n', 'coze', 'windmill', 'workflow', '工作流', 'activepieces')) return 'workflow';
  if (has('rag', 'fastgpt', 'anythingllm', 'openviking', '知识库')) return 'brain';
  if (has('searx', 'perplexica', 'meilisearch', 'search', '搜索')) return 'search';
  if (has('whisper', 'tts', 'speech', 'livekit', '语音')) return 'mic';
  if (has('jupyter', 'notebook', 'colab', 'comfyui', 'vllm', '算力', 'gpu')) return 'jupyter';
  if (has('openwebui', 'webui', 'ollama', 'llm', 'chatgpt', 'claude', 'gemini', 'dify', 'lobechat', 'agent', '智能体', 'ai')) return 'ai';
  if (has('code', 'vscode', 'ide', 'cursor', 'coder')) return 'code';
  if (has('gitea', 'gitlab', 'forgejo', 'github', 'git', 'repo')) return 'git';
  if (has('docker', 'portainer', 'dockge', 'kube', 'k8s', 'rancher', 'container', '容器')) return 'docker';
  if (has('postgres', 'mysql', 'mariadb', 'redis', 'mongo', 'sqlite', 'adminer', 'pgadmin', 'nocodb', 'supabase', 'database', '数据库')) return 'database';
  if (has('swagger', 'hoppscotch', 'apifox', 'postman', 'graphql', 'api')) return 'api';
  if (has('sentry', 'glitchtip', 'bug', '缺陷')) return 'bug';
  if (has('harbor', 'verdaccio', 'nexus', 'registry', '镜像')) return 'package';
  if (has('traefik', 'caddy', 'nginx', 'proxy', 'gateway', '网关')) return 'layers';
  if (has('proxmox', 'pve', 'esxi', 'unraid', '1panel', 'casaos', 'server', 'panel', 'node', '主机', '节点')) return 'server';
  if (has('pm2', '脉搏', 'uptime', 'kuma', 'beszel', 'healthcheck', '心跳')) return 'pulse';
  if (has('grafana', 'prometheus', 'netdata', 'metabase', 'redash', 'metric', 'monitor', '监控', '大盘')) return 'chart';
  if (has('loki', 'dozzle', 'kibana', 'elastic', 'sls', '日志', 'logs')) return 'logs';
  if (has('tailscale', 'headscale', 'wireguard', 'openwrt', 'adguard', 'clash', 'mihomo', 'vpn', '路由')) return 'network';
  if (has('vaultwarden', 'authelia', 'authentik', 'crowdsec', 'waf', 'shield', '安全')) return 'shield';
  if (has('it-tools', 'cyberchef', 'wrench', 'tool', '工具')) return 'wrench';
  if (has('terminal', 'tty', 'ssh', 'shell', 'console', 'cockpit', '终端')) return 'terminal';
  if (has('plane', 'vikunja', 'planka', 'linear', 'trello', 'jira', 'kanban', '看板', '任务')) return 'kanban';
  if (has('mattermost', 'rocketchat', 'element', 'matrix', 'vocechat', 'chat', '聊天')) return 'chat';
  if (has('roundcube', 'poste', 'mailhog', 'gotify', 'ntfy', 'bark', 'mail', 'smtp', '邮件')) return 'mail';
  if (has('cal.com', 'radicale', 'calendar', '日历', '排期')) return 'calendar';
  if (has('homepage', 'homer', 'linkding', 'karakeep', 'hoarder', 'bookmark', '书签', '导航')) return 'bookmark';
  if (has('freshrss', 'miniflux', 'rsshub', 'wallabag', 'readeck', 'rss', '订阅')) return 'rss';
  if (has('outline', 'bookstack', 'wiki', 'docs', 'doc', 'memo', 'siyuan', 'obsidian', 'notion', '笔记', '文档')) return 'doc';
  if (has('alist', 'openlist', 'nextcloud', 'owncloud', 'cloudreve', 'nas', 'drive', 'filebrowser', '网盘', '文件')) return 'folder';
  if (has('minio', 'syncthing', 'rclone', 'rustfs', 's3', 'cloud', 'sync')) return 'cloud';
  if (has('qbittorrent', 'transmission', 'aria2', 'moviepilot', 'download', '下载', 'pt', 'bt')) return 'download';
  if (has('duplicati', 'restic', 'kopia', 'backrest', 'backup', '备份')) return 'backup';
  if (has('pairdrop', 'pingvin', 'localsend', 'pastebin', 'share', '快传')) return 'share';
  if (has('immich', 'photoprism', 'lychee', 'mtphotos', 'photo', '相册', '图库')) return 'photo';
  if (has('navidrome', 'audiobookshelf', 'xiaomusic', 'plexamp', 'music', '音乐', '有声')) return 'music';
  if (has('calibre', 'kavita', 'komga', 'talebook', 'book', '漫画', '电子书')) return 'book';
  if (has('plex', 'jellyfin', 'emby', 'stremio', 'media', 'video', '影院', '影音')) return 'media';
  if (has('homeassistant', 'hass', 'homekit', 'zigbee', '家居', 'home')) return 'home';
  if (has('frigate', 'scrypted', 'go2rtc', 'nvr', 'camera', '摄像头')) return 'camera';
  return '';
}

export interface AccessModeMeta {
  key: AccessMode;
  label: string;
  shortLabel: string;
  badge: string;
  desc: string;
  Icon: LucideIcon;
  toneClass: string;
  activeSegmentClass: string;
}

export const ACCESS_MODES: AccessModeMeta[] = [
  {
    key: 'private',
    label: '仅本人登录',
    shortLabel: '私密',
    badge: '仅本人',
    desc: '公网与内网均需登录或令牌，可随时签发对外分享',
    Icon: Lock,
    toneClass: 'border border-[var(--color-border-subtle)] bg-[var(--color-bg-subtle)] text-[var(--color-text-secondary)]',
    activeSegmentClass: 'text-[var(--color-text-primary)]'
  },
  {
    key: 'lan',
    label: '内网免登',
    shortLabel: '内网免登',
    badge: '内网免登',
    desc: '局域网 / 节点小宝直连免登，公网访问仍需本人登录',
    Icon: Wifi,
    toneClass: 'border border-blue-200 bg-[var(--color-accent-primary-soft)] text-[var(--color-accent-primary)]',
    activeSegmentClass: 'text-[var(--color-accent-primary)]'
  },
  {
    key: 'lan_only',
    label: '仅限内网',
    shortLabel: '仅限内网',
    badge: '仅限内网',
    desc: '仅局域网 / 组网免登直通，禁止通过公网域名访问',
    Icon: Shield,
    toneClass: 'border border-emerald-200 bg-[var(--color-accent-ok-soft)] text-[var(--color-accent-ok)]',
    activeSegmentClass: 'text-[var(--color-accent-ok)]'
  },
  {
    key: 'public',
    label: '公开免登',
    shortLabel: '公开',
    badge: '公开',
    desc: '公网与内网任何人无需登录即可直访 HTTP 页面',
    Icon: Globe,
    toneClass: 'border border-amber-200 bg-[var(--color-accent-warn-soft)] text-[var(--color-accent-warn)]',
    activeSegmentClass: 'text-[var(--color-accent-warn)]'
  }
];

export function accessModeMeta(mode: AccessMode): AccessModeMeta {
  return ACCESS_MODES.find((a) => a.key === mode) || ACCESS_MODES[0];
}

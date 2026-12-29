import { toast } from 'sonner';
import type { AccessMode, ConsoleBootData, Service, Settings } from './types';

export const boot: ConsoleBootData = window.__KEYWAY_BOOT__ || {
  site_title: 'Keyway',
  username: 'owner',
  version: 'v1.0.0',
  port: 1314,
  asset_base: '',
  services: [],
  health: {},
  stats: {},
  settings: {}
};

export async function api<T = any>(path: string, opts: { method?: string; body?: unknown } = {}): Promise<T> {
  const init: RequestInit = {
    method: opts.method || 'GET',
    headers: {},
    credentials: 'same-origin'
  };
  if (opts.body !== undefined) {
    (init.headers as Record<string, string>)['Content-Type'] = 'application/json';
    init.body = JSON.stringify(opts.body);
  }
  const res = await fetch(path, init);
  if (res.status === 401) {
    window.location.href = '/_/auth/login';
    throw new Error('登录已过期，请重新登录');
  }
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(data.error || `请求失败 (${res.status})`);
  }
  return data as T;
}

export async function copyText(text: string, label = '已复制到剪贴板'): Promise<boolean> {
  try {
    if (navigator.clipboard && navigator.clipboard.writeText) {
      await navigator.clipboard.writeText(text);
      toast.success(label);
      return true;
    }
  } catch {
    // Fallback below
  }
  const ta = document.createElement('textarea');
  ta.value = text;
  ta.style.position = 'fixed';
  ta.style.opacity = '0';
  document.body.appendChild(ta);
  ta.select();
  let ok = false;
  try {
    ok = document.execCommand('copy');
    if (ok) toast.success(label);
    else toast.error('复制失败，请手动复制');
  } catch {
    toast.error('复制失败，请手动复制');
  }
  ta.remove();
  return ok;
}

export function serviceProxyURL(svc: Service): string {
  return `/p${svc.path}/`;
}

export function serviceAppURL(svc: Service): string {
  return `/_/app${svc.path}`;
}

export function serviceAccessMode(svc: Partial<Service> | null | undefined): AccessMode {
  const m = svc?.access_mode;
  if (m === 'private' || m === 'lan' || m === 'lan_only' || m === 'public') return m;
  return svc?.no_auth ? 'public' : 'private';
}

export function publicOrigin(settings?: Settings): string {
  const o = settings?.public_origin || '';
  return o ? o.replace(/\/+$/, '') : window.location.origin;
}

export function lanOrigin(settings?: Settings): string {
  const pub = (settings?.public_origin || '').replace(/\/+$/, '');
  const cur = window.location.origin.replace(/\/+$/, '');
  if (pub && cur !== pub) return cur;
  if (Array.isArray(boot.lan_origins) && boot.lan_origins.length) {
    return String(boot.lan_origins[0]).replace(/\/+$/, '');
  }
  return '';
}

export function servicePreferredURL(svc: Service, settings?: Settings): string {
  const mode = serviceAccessMode(svc);
  const lan = lanOrigin(settings);
  const origin = mode === 'lan_only' && lan ? lan : publicOrigin(settings);
  return origin + serviceProxyURL(svc);
}

export function isStandalonePWA(): boolean {
  return (
    (typeof window.matchMedia === 'function' && window.matchMedia('(display-mode: standalone)').matches) ||
    (window.navigator as Navigator & { standalone?: boolean }).standalone === true
  );
}

export function isIOSDevice(): boolean {
  const ua = navigator.userAgent || '';
  return /iPhone|iPad|iPod/i.test(ua) || (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1);
}

export function isMobileViewport(): boolean {
  return window.innerWidth < 900;
}

export function isRawIPHostname(h: string): boolean {
  const s = String(h || '').trim();
  return /^\d{1,3}(\.\d{1,3}){3}$/.test(s) || s.includes(':');
}

export function b64urlToBuf(str: string): ArrayBuffer {
  let s = String(str || '').replace(/-/g, '+').replace(/_/g, '/');
  while (s.length % 4) s += '=';
  const bin = atob(s);
  const arr = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) arr[i] = bin.charCodeAt(i);
  return arr.buffer;
}

export function bufToB64url(buf: ArrayBuffer): string {
  const bytes = new Uint8Array(buf);
  let bin = '';
  for (let i = 0; i < bytes.length; i++) bin += String.fromCharCode(bytes[i]);
  return btoa(bin).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

export function urlBase64ToUint8Array(base64String: string): Uint8Array<ArrayBuffer> {
  const s = String(base64String || '').replace(/-/g, '+').replace(/_/g, '/');
  const pad = '='.repeat((4 - (s.length % 4)) % 4);
  const raw = atob(s + pad);
  const out = new Uint8Array(new ArrayBuffer(raw.length));
  for (let i = 0; i < raw.length; i++) out[i] = raw.charCodeAt(i);
  return out;
}

export function firstChar(str?: string): string {
  const s = String(str || '').trim();
  return s ? Array.from(s)[0].toUpperCase() : 'K';
}

export function tintIndex(key?: string): number {
  const s = String(key || '');
  let h = 0;
  for (let i = 0; i < s.length; i++) {
    h = ((h << 5) - h + s.charCodeAt(i)) | 0;
  }
  return Math.abs(h) % 6;
}

export function fmtNum(n: number | null | undefined): string {
  if (n === null || n === undefined) return '—';
  return Number(n).toLocaleString('zh-CN');
}

export function fmtBytes(bytes: number | null | undefined): string {
  const b = Number(bytes) || 0;
  if (b < 1024) return `${b} B`;
  const units = ['KB', 'MB', 'GB', 'TB'];
  let v = b / 1024;
  let i = 0;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return `${v.toFixed(v >= 100 ? 0 : 1)} ${units[i]}`;
}

export function fmtRate(bytesPerSec: number): string {
  const b = Number(bytesPerSec) || 0;
  if (b <= 0) return '不限';
  return `${fmtBytes(b)}/s`;
}

export function fmtDuration(sec: number | null | undefined): string {
  const s = Math.max(0, Math.floor(Number(sec) || 0));
  if (s < 60) return `${s} 秒`;
  const m = Math.floor(s / 60);
  if (m < 60) return `${m} 分钟`;
  const h = Math.floor(m / 60);
  if (h < 24) return `${h} 小时 ${m % 60} 分`;
  const d = Math.floor(h / 24);
  return `${d} 天 ${h % 24} 小时`;
}

export function fmtTime(iso?: string): string {
  if (!iso) return '—';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
}

export function fmtRelativeTime(iso?: string): string {
  if (!iso) return '—';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  const diff = Math.floor((Date.now() - d.getTime()) / 1000);
  if (diff < 10) return '刚刚';
  if (diff < 60) return `${diff} 秒前`;
  if (diff < 3600) return `${Math.floor(diff / 60)} 分钟前`;
  if (diff < 86400) return `${Math.floor(diff / 3600)} 小时前`;
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

export function fmtTTL(sec?: number): string {
  const s = Number(sec) || 86400;
  if (s % 86400 === 0) return `${s / 86400} 天`;
  if (s % 3600 === 0) return `${s / 3600} 小时`;
  return `${s} 秒`;
}

export function slugPreview(rawPath: string, name: string): string {
  const cleaned = (rawPath || '').trim().replace(/^\/+|\/+$/g, '');
  if (cleaned) return cleaned;
  const fromName = (name || '').trim().toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '');
  return fromName || 'your-service';
}

export interface ParsedTarget {
  valid: boolean;
  scheme: 'http' | 'https';
  host: string;
  port: number;
  backendPath: string;
}

/**
 * Smart first-principles target parser:
 * Accepts "8080", ":8080", "127.0.0.1:8080", "100.64.0.12:3000/app",
 * "http://localhost:8888/lab", "https://192.168.1.5:8443", "[::1]:9000", etc.
 */
export function parseServiceTarget(raw: string): ParsedTarget {
  const s = String(raw || '').trim();
  if (!s) {
    return { valid: false, scheme: 'http', host: '', port: 0, backendPath: '' };
  }

  // Pure port shorthand: "8080" or ":8080" or ":8080/app"
  const portOnly = s.match(/^:?(\d{1,5})(\/.*)?$/);
  if (portOnly) {
    const port = Number(portOnly[1]);
    if (Number.isInteger(port) && port >= 1 && port <= 65535) {
      return {
        valid: true,
        scheme: 'http',
        host: '127.0.0.1',
        port,
        backendPath: portOnly[2] && portOnly[2] !== '/' ? portOnly[2] : ''
      };
    }
    return { valid: false, scheme: 'http', host: '127.0.0.1', port: 0, backendPath: '' };
  }

  const withScheme = /^https?:\/\//i.test(s) ? s : `http://${s}`;
  try {
    const u = new URL(withScheme);
    const scheme: 'http' | 'https' = u.protocol === 'https:' ? 'https' : 'http';
    const host = (u.hostname || '').replace(/^\[|\]$/g, '');
    const explicitPort = u.port ? Number(u.port) : 0;
    const port = explicitPort || (scheme === 'https' ? 443 : 80);
    const hasExplicitOrScheme = Boolean(explicitPort) || /^https?:\/\//i.test(s);
    if (!host || !hasExplicitOrScheme || !Number.isInteger(port) || port < 1 || port > 65535) {
      return { valid: false, scheme, host, port: 0, backendPath: '' };
    }
    const p = u.pathname && u.pathname !== '/' ? u.pathname : '';
    return { valid: true, scheme, host, port, backendPath: p };
  } catch {
    return { valid: false, scheme: 'http', host: '', port: 0, backendPath: '' };
  }
}

export function formatServiceTarget(scheme?: string, host?: string, port?: number, backendPath?: string): string {
  if (!host || !port) return '';
  const sc = scheme === 'https' ? 'https' : 'http';
  const isIPv6 = host.includes(':');
  const h = isIPv6 ? `[${host}]` : host;
  const bp = backendPath && backendPath !== '/' ? backendPath : '';
  if (sc === 'http' && !bp) {
    return `${h}:${port}`;
  }
  return `${sc}://${h}:${port}${bp}`;
}

export const ACTION_LABELS: Record<string, string> = {
  setup_completed: '完成初始化',
  login: '登录成功',
  login_failed: '登录失败',
  login_blocked: '登录限流拦截',
  logout: '退出登录',
  '2fa_passed': '两步验证通过',
  '2fa_failed': '两步验证失败',
  '2fa_enrolled': '绑定两步验证',
  '2fa_rotated': '更换两步验证',
  '2fa_reset': '重置两步验证',
  passkey_added: '绑定 Passkey',
  passkey_removed: '移除 Passkey',
  passkey_login: 'Passkey 登录',
  password_changed: '修改密码',
  session_revoked: '下线单台设备',
  sessions_revoked: '吊销全部会话',
  service_added: '添加服务',
  service_updated: '更新服务',
  service_deleted: '删除服务',
  service_layout: '调整布局',
  token_created: '创建访问令牌',
  token_revoked: '吊销访问令牌',
  share_created: '创建对外分享',
  share_revoked: '吊销对外分享',
  share_pruned: '清理失效分享',
  settings_updated: '修改网关设置',
  backup_exported: '导出备份数据',
  push_subscribed: '订阅系统推送',
  push_unsubscribed: '取消推送订阅',
  push_sent: '发送系统推送'
};

export const RESULT_LABELS: Record<string, string> = {
  ok: '成功',
  failed: '失败',
  denied: '拒绝'
};

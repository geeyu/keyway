import { fmtTime } from './api';
import type { ShareCapability, ShareLink } from './types';

export const CAP_LABELS: Record<ShareCapability, string> = {
  readonly: '只读',
  interactive: '可写',
  realtime: '实时 WS'
};

export function formatSharePath(p?: string): string {
  if (!p) return '';
  try {
    return decodeURIComponent(p);
  } catch {
    return p;
  }
}

export function normalizeSharePath(p?: string): string {
  const raw = formatSharePath((p || '').trim()).trim();
  if (!raw || raw === '/') return '';
  const withLead = raw.startsWith('/') ? raw : `/${raw}`;
  return withLead.replace(/\/{2,}/g, '/').replace(/\/+$/, '');
}

export function isShareExhausted(sh: ShareLink): boolean {
  return sh.max_uses > 0 && sh.used_count >= sh.max_uses;
}

export function formatExpiryShort(iso?: string): string {
  if (!iso) return '永久有效';
  const target = new Date(iso).getTime();
  if (Number.isNaN(target)) return fmtTime(iso);
  const diffMs = target - Date.now();
  if (diffMs <= 0) return '已过期';
  const diffMin = Math.floor(diffMs / 60000);
  if (diffMin < 60) return `剩余 ${Math.max(1, diffMin)} 分钟`;
  const diffHours = Math.floor(diffMin / 60);
  if (diffHours < 48) return `剩余 ${diffHours} 小时`;
  const diffDays = Math.floor(diffHours / 24);
  if (diffDays <= 60) return `剩余 ${diffDays} 天`;
  return `截止 ${fmtTime(iso).slice(0, 16)}`;
}

export function formatUsage(sh: ShareLink): string {
  return sh.max_uses > 0 ? `${sh.used_count} / ${sh.max_uses}` : `${sh.used_count} / 不限`;
}

export function generateReadablePasscode(length = 6): string {
  const alphabet = '23456789ABCDEFGHJKLMNPQRSTUVWXYZ';
  const bytes = new Uint8Array(length);
  if (typeof crypto !== 'undefined' && crypto.getRandomValues) {
    crypto.getRandomValues(bytes);
  } else {
    for (let i = 0; i < length; i++) bytes[i] = Math.floor(Math.random() * 256);
  }
  let out = '';
  for (let i = 0; i < length; i++) {
    out += alphabet[bytes[i] % alphabet.length];
  }
  return out;
}

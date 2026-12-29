import type { Service } from './types';

export type HostToChildMessage =
  | { type: 'keyway:theme'; dark: boolean; mood: string }
  | { type: 'keyway:back' };

export type ChildToHostMessage =
  | { type: 'keyway:ready' }
  | { type: 'keyway:open-home' }
  | { type: 'keyway:open-cmd' }
  | {
      type: 'keyway:nav';
      path?: string;
      title?: string;
      subTitle?: string;
      canBack?: boolean;
      backLabel?: string;
    }
  | {
      type: 'keyway:share';
      path?: string;
      title?: string;
    };

export function postHostMessage(win: Window | null | undefined, msg: HostToChildMessage): void {
  if (!win) return;
  try {
    win.postMessage(msg, window.location.origin);
  } catch {
    // ignore cross-origin frames
  }
}

export function parseChildMessage(raw: unknown): ChildToHostMessage | null {
  if (!raw || typeof raw !== 'object') return null;
  const d = raw as Record<string, unknown>;
  switch (d.type) {
    case 'keyway:ready':
      return { type: 'keyway:ready' };
    case 'keyway:open-home':
      return { type: 'keyway:open-home' };
    case 'keyway:open-cmd':
      return { type: 'keyway:open-cmd' };
    case 'keyway:nav':
      return {
        type: 'keyway:nav',
        path: typeof d.path === 'string' ? d.path : undefined,
        title: typeof d.title === 'string' ? d.title : undefined,
        subTitle: typeof d.subTitle === 'string' ? d.subTitle : undefined,
        canBack: Boolean(d.canBack),
        backLabel: typeof d.backLabel === 'string' && d.backLabel ? d.backLabel : undefined
      };
    case 'keyway:share':
      return {
        type: 'keyway:share',
        path: typeof d.path === 'string' ? d.path : undefined,
        title: typeof d.title === 'string' ? d.title : undefined
      };
    default:
      return null;
  }
}

export function cleanShareSubpath(raw: string, svc: Service): string {
  const trimmed = (raw || '').trim();
  if (!trimmed || trimmed === '/') return '';
  try {
    const u = new URL(trimmed, window.location.origin);
    let p = u.pathname || '';
    const pfx = `/p${svc.path}`.replace(/\/+$/, '');
    if (p === pfx || p === `${pfx}/`) return '';
    if (p.startsWith(`${pfx}/`)) {
      p = p.slice(pfx.length);
    }
    if (!p || p === '/') return '';
    u.searchParams.delete('embed');
    u.searchParams.delete('from');
    const qs = u.searchParams.toString();
    return qs ? `${p}?${qs}` : p;
  } catch {
    return trimmed.startsWith('/') ? trimmed : `/${trimmed}`;
  }
}

export function extractIframeSubpath(frame: HTMLIFrameElement | null, svc: Service): string {
  if (!frame?.contentWindow) return '';
  try {
    const loc = frame.contentWindow.location;
    if (!loc || !loc.href || loc.href === 'about:blank') return '';
    const pfx = `/p${svc.path}`.replace(/\/+$/, '');
    let p = loc.pathname || '';
    if (p === pfx || p === `${pfx}/`) return '';
    if (!p.startsWith(`${pfx}/`)) return '';
    p = p.slice(pfx.length);
    if (!p || p === '/') return '';
    const params = new URLSearchParams(loc.search || '');
    params.delete('embed');
    params.delete('from');
    const qs = params.toString();
    return qs ? `${p}?${qs}` : p;
  } catch {
    return '';
  }
}

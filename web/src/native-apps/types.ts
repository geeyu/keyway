import type { Service } from '../lib/types';

export interface ChildNavState {
  title?: string;
  subTitle?: string;
  canBack?: boolean;
  backLabel?: string;
  currentPath?: string;
}

export interface NativeModuleProps {
  service: Service;
  basePath: string;
  active: boolean;
  reloadTick: number;
  backSignal: number;
  onNavChange: (nav: ChildNavState) => void;
  onRequestShare: (path: string, title?: string) => void;
}

export type NativeAppKind = 'pm2' | 'shipit' | 'reports' | null;

export function resolveNativeKind(svc: Service): NativeAppKind {
  const id = (svc.id || '').toLowerCase();
  const path = (svc.path || '').toLowerCase().replace(/\/+$/, '');
  if (id === 'pm2' || id.startsWith('pm2-') || path === '/pm2' || path.startsWith('/pm2-')) {
    return 'pm2';
  }
  if (id === 'shipit' || path === '/shipit') {
    return 'shipit';
  }
  if (id === 'report-hub' || id === 'reports' || path === '/reports') {
    return 'reports';
  }
  return null;
}

import { lazy, type ComponentType, type LazyExoticComponent } from 'react';
import type { Service } from '../lib/types';
import type { NativeModuleProps } from './types';

export interface NativeAppAdapter {
  id: string;
  match: (svc: Service) => boolean;
  Component: LazyExoticComponent<ComponentType<NativeModuleProps>>;
}

const Pm2NativeView = lazy(() =>
  import('./Pm2NativeView').then((m) => ({ default: m.Pm2NativeView }))
);
const ShipitNativeView = lazy(() =>
  import('./ShipitNativeView').then((m) => ({ default: m.ShipitNativeView }))
);
const ReportsNativeView = lazy(() =>
  import('./ReportsNativeView').then((m) => ({ default: m.ReportsNativeView }))
);

/**
 * Declarative registry of built-in native workspace adapters.
 * Adding a new native view requires registering an adapter here without
 * modifying AppWorkspaceView dispatch logic.
 */
export const NATIVE_APP_REGISTRY: NativeAppAdapter[] = [
  {
    id: 'pm2',
    match: (svc) => {
      const id = (svc.id || '').toLowerCase();
      const path = (svc.path || '').toLowerCase().replace(/\/+$/, '');
      return id === 'pm2' || id.startsWith('pm2-') || path === '/pm2' || path.startsWith('/pm2-');
    },
    Component: Pm2NativeView
  },
  {
    id: 'shipit',
    match: (svc) => {
      const id = (svc.id || '').toLowerCase();
      const path = (svc.path || '').toLowerCase().replace(/\/+$/, '');
      return id === 'shipit' || path === '/shipit';
    },
    Component: ShipitNativeView
  },
  {
    id: 'reports',
    match: (svc) => {
      const id = (svc.id || '').toLowerCase();
      const path = (svc.path || '').toLowerCase().replace(/\/+$/, '');
      return id === 'report-hub' || id === 'reports' || path === '/reports';
    },
    Component: ReportsNativeView
  }
];

export function findNativeAdapter(svc: Service | null | undefined): NativeAppAdapter | null {
  if (!svc) return null;
  for (const adapter of NATIVE_APP_REGISTRY) {
    if (adapter.match(svc)) return adapter;
  }
  return null;
}

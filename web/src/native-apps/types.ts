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

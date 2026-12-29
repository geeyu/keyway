import React, { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState } from 'react';
import { toast } from 'sonner';
import { api, boot } from './api';
import type {
  HealthState,
  Service,
  Settings,
  ShareCreatorPreset,
  SharePageContext,
  StatsSnapshot,
  TabKey
} from './types';

export interface ConfirmOptions {
  title: string;
  message: string;
  confirmLabel?: string;
  danger?: boolean;
}

export interface NavigationContextValue {
  tab: TabKey;
  setTab: (t: TabKey) => void;
  activeServiceId: string | null;
  openServiceIds: string[];
  workspaceFocused: boolean;
  setWorkspaceFocused: (v: boolean) => void;
  openApp: (svc: Service) => void;
  closeApp: (targetTab?: TabKey) => void;
  closeSession: (svcId: string) => void;
  sharesServiceFilter: string;
  setSharesServiceFilter: (serviceId: string) => void;
  openSharesManager: (serviceId?: string) => void;
}

export interface SearchContextValue {
  searchQuery: string;
  setSearchQuery: (q: string) => void;
}

export interface GatewayDataContextValue {
  services: Service[];
  activeSharesCount: number;
  setActiveSharesCount: (n: number) => void;
  sharesRevision: number;
  bumpSharesRevision: () => void;
  settings: Settings;
  pushSubscribed: boolean;
  setPushSubscribed: (v: boolean) => void;
  reloadServices: () => Promise<void>;
  updateSettingsLocal: (st: Settings) => void;
  workspacePages: Record<string, SharePageContext>;
  setWorkspacePage: (svcId: string, page: SharePageContext | null) => void;
}

export interface TelemetryContextValue {
  health: Record<string, HealthState>;
  stats: StatsSnapshot;
  sseConnected: boolean;
  probing: boolean;
  refreshStats: (silent?: boolean) => Promise<void>;
  probeHealth: () => Promise<void>;
}

export interface OverlayActionsContextValue {
  setCmdOpen: (v: boolean) => void;
  openEditor: (svc: Service | null, preset?: Partial<Service>) => void;
  closeEditor: () => void;
  setActionSvc: (svc: Service | null) => void;
  setDetailSvc: (svc: Service | null) => void;
  openShare: (svc: Service, ctx?: SharePageContext | null) => void;
  openNewShare: (preset?: ShareCreatorPreset | null) => void;
  closeShareCreator: () => void;
  setInstallOpen: (v: boolean) => void;
  confirm: (opts: ConfirmOptions) => Promise<boolean>;
  closeConfirm: (result: boolean) => void;
}

export interface OverlayStateContextValue {
  cmdOpen: boolean;
  editorState: { open: boolean; service: Service | null; preset?: Partial<Service> };
  actionSvc: Service | null;
  detailSvc: Service | null;
  shareCreatorState: { open: boolean; preset: ShareCreatorPreset | null };
  installOpen: boolean;
  confirmState: (ConfirmOptions & { open: boolean; resolve?: (v: boolean) => void }) | null;
}

export type KeywayContextValue = NavigationContextValue &
  SearchContextValue &
  GatewayDataContextValue &
  TelemetryContextValue &
  OverlayActionsContextValue &
  OverlayStateContextValue;

const NavigationContext = createContext<NavigationContextValue | null>(null);
const SearchContext = createContext<SearchContextValue | null>(null);
const GatewayDataContext = createContext<GatewayDataContextValue | null>(null);
const TelemetryContext = createContext<TelemetryContextValue | null>(null);
const OverlayActionsContext = createContext<OverlayActionsContextValue | null>(null);
const OverlayStateContext = createContext<OverlayStateContextValue | null>(null);

function resolveInitialTab(): TabKey {
  const h = window.location.hash.replace('#', '');
  if (h === 'shares' || h === 'share') return 'shares';
  if (h === 'logs' || h === 'audit') return 'logs';
  if (h === 'pulse' || h === 'overview') return 'pulse';
  if (h === 'me' || h === 'security' || h === 'settings') return 'me';
  return 'apps';
}

function resolveInitialAppSlug(): string | null {
  const h = window.location.hash.replace(/^#/, '');
  if (!h.startsWith('app/')) return null;
  const slug = decodeURIComponent(h.slice(4)).replace(/^\/+|\/+$/g, '');
  return slug || null;
}

function findServiceBySlug(services: Service[], slug: string | null): Service | null {
  if (!slug) return null;
  const want = '/' + slug.replace(/^\/+|\/+$/g, '');
  return services.find((s) => s.path === want || s.id === slug) || null;
}

export function KeywayProvider({ children }: { children: React.ReactNode }) {
  const [tab, setTabRaw] = useState<TabKey>(resolveInitialTab);
  const [searchQuery, setSearchQuery] = useState('');

  const [services, setServices] = useState<Service[]>(() => (Array.isArray(boot.services) ? boot.services : []));
  const [activeSharesCount, setActiveSharesCount] = useState<number>(() =>
    typeof boot.active_shares === 'number' ? boot.active_shares : 0
  );
  const [sharesRevision, setSharesRevision] = useState(0);
  const [sharesServiceFilter, setSharesServiceFilter] = useState('');
  const [activeServiceId, setActiveServiceId] = useState<string | null>(() => {
    const initialList = Array.isArray(boot.services) ? boot.services : [];
    return findServiceBySlug(initialList, resolveInitialAppSlug())?.id || null;
  });
  const [openServiceIds, setOpenServiceIds] = useState<string[]>(() => {
    const initialList = Array.isArray(boot.services) ? boot.services : [];
    const hit = findServiceBySlug(initialList, resolveInitialAppSlug());
    return hit ? [hit.id] : [];
  });
  const [workspaceFocused, setWorkspaceFocused] = useState(false);
  const [health, setHealth] = useState<Record<string, HealthState>>(() => boot.health || {});
  const [stats, setStats] = useState<StatsSnapshot>(() => boot.stats || {});
  const [settings, setSettings] = useState<Settings>(() => boot.settings || {});
  const [sseConnected, setSseConnected] = useState(false);
  const [probing, setProbing] = useState(false);
  const [pushSubscribed, setPushSubscribed] = useState(false);

  const [cmdOpen, setCmdOpen] = useState(false);
  const [editorState, setEditorState] = useState<{ open: boolean; service: Service | null; preset?: Partial<Service> }>({
    open: false,
    service: null
  });
  const [actionSvc, setActionSvc] = useState<Service | null>(null);
  const [detailSvc, setDetailSvc] = useState<Service | null>(null);
  const [shareCreatorState, setShareCreatorState] = useState<{
    open: boolean;
    preset: ShareCreatorPreset | null;
  }>({ open: false, preset: null });
  const [workspacePages, setWorkspacePages] = useState<Record<string, SharePageContext>>({});
  const [installOpen, setInstallOpen] = useState(false);
  const [confirmState, setConfirmState] = useState<
    (ConfirmOptions & { open: boolean; resolve?: (v: boolean) => void }) | null
  >(null);

  const sseRef = useRef<EventSource | null>(null);
  const lastWakeRef = useRef(0);
  const cmdOpenRef = useRef(cmdOpen);
  cmdOpenRef.current = cmdOpen;

  const activeServiceIdRef = useRef<string | null>(activeServiceId);
  activeServiceIdRef.current = activeServiceId;
  const openServiceIdsRef = useRef<string[]>(openServiceIds);
  openServiceIdsRef.current = openServiceIds;
  const servicesRef = useRef<Service[]>(services);
  servicesRef.current = services;
  const suppressPopReopenUntilRef = useRef(0);
  const siteTitleRef = useRef(settings.site_title || boot.site_title || 'Keyway');
  siteTitleRef.current = settings.site_title || boot.site_title || 'Keyway';

  const openApp = useCallback((svc: Service) => {
    suppressPopReopenUntilRef.current = 0;
    const wasInApp = Boolean(activeServiceIdRef.current);
    activeServiceIdRef.current = svc.id;
    setActiveServiceId(svc.id);
    setOpenServiceIds((prev) => {
      const next = prev.includes(svc.id) ? prev : [...prev, svc.id];
      return next.length > 6 ? next.slice(next.length - 6) : next;
    });
    const slug = (svc.path || svc.id).replace(/^\/+|\/+$/g, '');
    const nextHash = '#app/' + encodeURIComponent(slug);
    if (window.location.hash !== nextHash) {
      if (!wasInApp && history.pushState) {
        history.pushState({ kwApp: svc.id }, '', nextHash);
      } else if (history.replaceState) {
        history.replaceState({ kwApp: svc.id }, '', nextHash);
      } else {
        window.location.hash = nextHash;
      }
    }
    document.title = `${svc.name} — ${siteTitleRef.current}`;
  }, []);

  const closeApp = useCallback((targetTab?: TabKey) => {
    activeServiceIdRef.current = null;
    setActiveServiceId(null);
    setWorkspaceFocused(false);
    const nextTab = targetTab || 'apps';
    setTabRaw(nextTab);
    const nextHash = '#' + nextTab;
    const pushedByUs = Boolean(
      history.state && typeof history.state === 'object' && 'kwApp' in history.state
    );
    if ((!targetTab || targetTab === 'apps') && pushedByUs) {
      suppressPopReopenUntilRef.current = Date.now() + 250;
      history.back();
      window.setTimeout(() => {
        if (!activeServiceIdRef.current && window.location.hash.startsWith('#app/') && history.replaceState) {
          history.replaceState(null, '', nextHash);
        }
      }, 120);
    } else if (window.location.hash !== nextHash) {
      if (history.replaceState) {
        history.replaceState(null, '', nextHash);
      } else {
        window.location.hash = nextHash;
      }
    }
    document.title = `控制台 — ${siteTitleRef.current}`;
  }, []);

  const closeSession = useCallback(
    (svcId: string) => {
      const remaining = openServiceIdsRef.current.filter((id) => id !== svcId);
      setOpenServiceIds(remaining);
      setWorkspacePages((prev) => {
        if (!prev[svcId]) return prev;
        const next = { ...prev };
        delete next[svcId];
        return next;
      });
      if (activeServiceIdRef.current === svcId) {
        const fallbackId = remaining[remaining.length - 1];
        const fallbackSvc = fallbackId
          ? servicesRef.current.find((s) => s.id === fallbackId) || null
          : null;
        if (fallbackSvc) {
          openApp(fallbackSvc);
        } else {
          closeApp('apps');
        }
      }
    },
    [openApp, closeApp]
  );

  const setTab = useCallback((t: TabKey) => {
    setActiveServiceId(null);
    setWorkspaceFocused(false);
    setSearchQuery('');
    if (t !== 'shares') setSharesServiceFilter('');
    setTabRaw(t);
    const nextHash = '#' + t;
    if (window.location.hash !== nextHash && history.replaceState) {
      history.replaceState(null, '', nextHash);
    }
    document.title = `控制台 — ${siteTitleRef.current}`;
    window.scrollTo({ top: 0, behavior: 'instant' as ScrollBehavior });
  }, []);

  const openSharesManager = useCallback(
    (serviceId?: string) => {
      setSharesServiceFilter(serviceId || '');
      setTab('shares');
    },
    [setTab]
  );

  useEffect(() => {
    const syncFromHash = () => {
      const slug = resolveInitialAppSlug();
      if (slug) {
        if (Date.now() < suppressPopReopenUntilRef.current) {
          if (history.replaceState) {
            history.replaceState(null, '', '#apps');
          }
          setActiveServiceId(null);
          return;
        }
        const svc = findServiceBySlug(services, slug);
        if (svc) {
          setActiveServiceId(svc.id);
          setOpenServiceIds((prev) => (prev.includes(svc.id) ? prev : [...prev, svc.id]));
          return;
        }
      }
      setActiveServiceId(null);
      setTabRaw(resolveInitialTab());
    };
    window.addEventListener('hashchange', syncFromHash);
    window.addEventListener('popstate', syncFromHash);
    return () => {
      window.removeEventListener('hashchange', syncFromHash);
      window.removeEventListener('popstate', syncFromHash);
    };
  }, [services]);

  const reloadServices = useCallback(async () => {
    try {
      const data = await api<{ services?: Service[]; health?: Record<string, HealthState> }>('/_/api/services');
      const next = data.services || [];
      setServices(next);
      if (data.health) setHealth(data.health);

      // Evict deleted services from keep-alive workspace & return cleanly to #apps if active was deleted.
      const aliveIds = new Set(next.map((s) => s.id));
      setOpenServiceIds((prev) => {
        const filtered = prev.filter((id) => aliveIds.has(id));
        return filtered.length === prev.length ? prev : filtered;
      });
      if (activeServiceIdRef.current && !aliveIds.has(activeServiceIdRef.current)) {
        closeApp('apps');
      }
    } catch (err: any) {
      toast.error(err.message || '加载服务失败');
    }
  }, [closeApp]);

  const refreshStats = useCallback(async (silent = true) => {
    try {
      const data = await api<{ stats?: StatsSnapshot; health?: Record<string, HealthState> }>('/_/api/stats');
      if (data.stats) setStats(data.stats);
      if (data.health) setHealth(data.health);
      if (!silent) toast.success('已刷新实时指标');
    } catch (err: any) {
      if (!silent) toast.error(err.message || '刷新失败');
    }
  }, []);

  const probeHealth = useCallback(async () => {
    setProbing(true);
    try {
      const data = await api<{ health?: Record<string, HealthState> }>('/_/api/health', { method: 'POST' });
      if (data.health) setHealth(data.health);
      toast.success('已完成连通状态探测');
    } catch (err: any) {
      toast.error(err.message || '探测失败');
    } finally {
      setProbing(false);
    }
  }, []);

  const connectSSE = useCallback(() => {
    if (typeof window.EventSource !== 'function' || sseRef.current) return;
    try {
      const es = new EventSource('/_/api/events');
      sseRef.current = es;
      es.addEventListener('open', () => setSseConnected(true));
      es.addEventListener('health', (e: MessageEvent) => {
        try {
          const msg = JSON.parse(e.data);
          if (msg.health) setHealth(msg.health);
          if (msg.stats) setStats(msg.stats);
        } catch {
          // ignore malformed frame
        }
      });
      es.addEventListener('error', () => setSseConnected(false));
    } catch {
      setSseConnected(false);
    }
  }, []);

  const clearBadge = useCallback(() => {
    const nav = navigator as Navigator & { clearAppBadge?: () => Promise<void> };
    if (nav && typeof nav.clearAppBadge === 'function') {
      nav.clearAppBadge().catch(() => {});
    }
  }, []);

  // SSE + iOS foreground wake lifecycle — completely isolated from overlay state (e.g. cmdOpen)
  useEffect(() => {
    connectSSE();
    clearBadge();

    (async () => {
      try {
        if ('serviceWorker' in navigator && 'PushManager' in window) {
          const reg = await navigator.serviceWorker.getRegistration('/');
          const sub = reg?.pushManager ? await reg.pushManager.getSubscription() : null;
          setPushSubscribed(Boolean(sub));
        }
      } catch {
        // ignore
      }
    })();

    const onWake = () => {
      if (document.visibilityState !== 'visible') return;
      clearBadge();
      if (!sseRef.current || sseRef.current.readyState === 2) {
        sseRef.current?.close();
        sseRef.current = null;
        connectSSE();
      }
      const now = Date.now();
      if (now - lastWakeRef.current > 4000) {
        lastWakeRef.current = now;
        refreshStats(true);
      }
    };

    document.addEventListener('visibilitychange', onWake);
    window.addEventListener('focus', clearBadge);
    return () => {
      document.removeEventListener('visibilitychange', onWake);
      window.removeEventListener('focus', clearBadge);
      sseRef.current?.close();
      sseRef.current = null;
    };
  }, [clearBadge, connectSSE, refreshStats]);

  // Global keyboard shortcuts (⌘K / /) isolated so toggling palette never tears down SSE
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const tag = (e.target as HTMLElement)?.tagName || '';
      const typing = tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT';
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        setCmdOpen((v) => !v);
      } else if (!typing && e.key === '/' && !cmdOpenRef.current && !document.querySelector('[role="dialog"]')) {
        const topInput = document.getElementById('kw-top-search') as HTMLInputElement | null;
        if (topInput) {
          e.preventDefault();
          topInput.focus();
        } else {
          e.preventDefault();
          setCmdOpen(true);
        }
      }
    };
    document.addEventListener('keydown', onKey);
    return () => document.removeEventListener('keydown', onKey);
  }, []);

  const openEditor = useCallback((service: Service | null, preset?: Partial<Service>) => {
    setEditorState({ open: true, service, preset });
  }, []);

  const closeEditor = useCallback(() => {
    setEditorState((prev) => ({ ...prev, open: false }));
  }, []);

  const openShare = useCallback((svc: Service, ctx?: SharePageContext | null) => {
    setShareCreatorState({
      open: true,
      preset: {
        targetType: 'service',
        service: svc,
        context: ctx && ctx.targetPath ? ctx : null
      }
    });
  }, []);

  const openNewShare = useCallback((preset?: ShareCreatorPreset | null) => {
    setShareCreatorState({
      open: true,
      preset: preset ?? null
    });
  }, []);

  const closeShareCreator = useCallback(() => {
    setShareCreatorState((prev) => ({ ...prev, open: false }));
  }, []);

  const bumpSharesRevision = useCallback(() => {
    setSharesRevision((v) => v + 1);
  }, []);

  const setWorkspacePage = useCallback((svcId: string, page: SharePageContext | null) => {
    setWorkspacePages((prev) => {
      if (!page || !page.targetPath) {
        if (!prev[svcId]) return prev;
        const next = { ...prev };
        delete next[svcId];
        return next;
      }
      const cur = prev[svcId];
      if (cur && cur.targetPath === page.targetPath && cur.pageTitle === page.pageTitle) {
        return prev;
      }
      return { ...prev, [svcId]: page };
    });
  }, []);

  const confirm = useCallback((opts: ConfirmOptions) => {
    return new Promise<boolean>((resolve) => {
      setConfirmState({ ...opts, open: true, resolve });
    });
  }, []);

  const closeConfirm = useCallback((result: boolean) => {
    setConfirmState((prev) => {
      prev?.resolve?.(result);
      return null;
    });
  }, []);

  const updateSettingsLocal = useCallback((st: Settings) => {
    setSettings(st);
    if (st.site_title) document.title = `控制台 — ${st.site_title}`;
  }, []);

  const navValue = useMemo<NavigationContextValue>(
    () => ({
      tab,
      setTab,
      activeServiceId,
      openServiceIds,
      workspaceFocused,
      setWorkspaceFocused,
      openApp,
      closeApp,
      closeSession,
      sharesServiceFilter,
      setSharesServiceFilter,
      openSharesManager
    }),
    [tab, setTab, activeServiceId, openServiceIds, workspaceFocused, openApp, closeApp, closeSession, sharesServiceFilter, openSharesManager]
  );

  const searchValue = useMemo<SearchContextValue>(
    () => ({ searchQuery, setSearchQuery }),
    [searchQuery]
  );

  const dataValue = useMemo<GatewayDataContextValue>(
    () => ({
      services,
      activeSharesCount,
      setActiveSharesCount,
      sharesRevision,
      bumpSharesRevision,
      settings,
      pushSubscribed,
      setPushSubscribed,
      reloadServices,
      updateSettingsLocal,
      workspacePages,
      setWorkspacePage
    }),
    [services, activeSharesCount, sharesRevision, bumpSharesRevision, settings, pushSubscribed, reloadServices, updateSettingsLocal, workspacePages, setWorkspacePage]
  );

  const telemetryValue = useMemo<TelemetryContextValue>(
    () => ({
      health,
      stats,
      sseConnected,
      probing,
      refreshStats,
      probeHealth
    }),
    [health, stats, sseConnected, probing, refreshStats, probeHealth]
  );

  const overlayActionsValue = useMemo<OverlayActionsContextValue>(
    () => ({
      setCmdOpen,
      openEditor,
      closeEditor,
      setActionSvc,
      setDetailSvc,
      openShare,
      openNewShare,
      closeShareCreator,
      setInstallOpen,
      confirm,
      closeConfirm
    }),
    [openEditor, closeEditor, openShare, openNewShare, closeShareCreator, confirm, closeConfirm]
  );

  const overlayStateValue = useMemo<OverlayStateContextValue>(
    () => ({
      cmdOpen,
      editorState,
      actionSvc,
      detailSvc,
      shareCreatorState,
      installOpen,
      confirmState
    }),
    [cmdOpen, editorState, actionSvc, detailSvc, shareCreatorState, installOpen, confirmState]
  );

  return (
    <OverlayActionsContext.Provider value={overlayActionsValue}>
      <GatewayDataContext.Provider value={dataValue}>
        <NavigationContext.Provider value={navValue}>
          <SearchContext.Provider value={searchValue}>
            <TelemetryContext.Provider value={telemetryValue}>
              <OverlayStateContext.Provider value={overlayStateValue}>
                {children}
              </OverlayStateContext.Provider>
            </TelemetryContext.Provider>
          </SearchContext.Provider>
        </NavigationContext.Provider>
      </GatewayDataContext.Provider>
    </OverlayActionsContext.Provider>
  );
}

export function useNavigation(): NavigationContextValue {
  const ctx = useContext(NavigationContext);
  if (!ctx) throw new Error('useNavigation must be used within KeywayProvider');
  return ctx;
}

export function useSearch(): SearchContextValue {
  const ctx = useContext(SearchContext);
  if (!ctx) throw new Error('useSearch must be used within KeywayProvider');
  return ctx;
}

export function useGatewayData(): GatewayDataContextValue {
  const ctx = useContext(GatewayDataContext);
  if (!ctx) throw new Error('useGatewayData must be used within KeywayProvider');
  return ctx;
}

export function useTelemetry(): TelemetryContextValue {
  const ctx = useContext(TelemetryContext);
  if (!ctx) throw new Error('useTelemetry must be used within KeywayProvider');
  return ctx;
}

export function useOverlayActions(): OverlayActionsContextValue {
  const ctx = useContext(OverlayActionsContext);
  if (!ctx) throw new Error('useOverlayActions must be used within KeywayProvider');
  return ctx;
}

export function useOverlayState(): OverlayStateContextValue {
  const ctx = useContext(OverlayStateContext);
  if (!ctx) throw new Error('useOverlayState must be used within KeywayProvider');
  return ctx;
}

/**
 * Convenience composite hook for sheets/views that intentionally consume multiple domains.
 * Hot layout components should subscribe directly to the granular hooks above.
 */
export function useKeyway(): KeywayContextValue {
  const nav = useNavigation();
  const search = useSearch();
  const data = useGatewayData();
  const telemetry = useTelemetry();
  const actions = useOverlayActions();
  const overlays = useOverlayState();
  return useMemo(
    () => ({ ...nav, ...search, ...data, ...telemetry, ...actions, ...overlays }),
    [nav, search, data, telemetry, actions, overlays]
  );
}

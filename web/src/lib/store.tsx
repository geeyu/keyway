import React, { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState } from 'react';
import { toast } from 'sonner';
import { api, boot } from './api';
import type {
  HealthState,
  MoodKey,
  Service,
  Settings,
  ShareCreatorPreset,
  SharePageContext,
  StatsSnapshot,
  TabKey,
  ThemePref
} from './types';

interface ConfirmOptions {
  title: string;
  message: string;
  confirmLabel?: string;
  danger?: boolean;
}

interface KeywayContextValue {
  tab: TabKey;
  setTab: (t: TabKey) => void;
  searchQuery: string;
  setSearchQuery: (q: string) => void;
  activeServiceId: string | null;
  openServiceIds: string[];
  workspaceFocused: boolean;
  setWorkspaceFocused: (v: boolean) => void;
  openApp: (svc: Service) => void;
  closeApp: (targetTab?: TabKey) => void;
  themePref: ThemePref;
  setThemePref: (p: ThemePref) => void;
  isDark: boolean;
  mood: MoodKey;
  setMood: (m: MoodKey) => void;

  services: Service[];
  activeSharesCount: number;
  setActiveSharesCount: (n: number) => void;
  sharesRevision: number;
  bumpSharesRevision: () => void;
  sharesServiceFilter: string;
  setSharesServiceFilter: (serviceId: string) => void;
  health: Record<string, HealthState>;
  stats: StatsSnapshot;
  settings: Settings;
  sseConnected: boolean;
  pushSubscribed: boolean;
  setPushSubscribed: (v: boolean) => void;

  reloadServices: () => Promise<void>;
  refreshStats: (silent?: boolean) => Promise<void>;
  probeHealth: () => Promise<void>;
  probing: boolean;
  updateSettingsLocal: (st: Settings) => void;
  clearFaviconFail: (id: string) => void;
  isFaviconFailed: (id: string) => boolean;
  markFaviconFailed: (id: string) => void;

  // Global overlays & sheets
  cmdOpen: boolean;
  setCmdOpen: (v: boolean) => void;
  editorState: { open: boolean; service: Service | null; preset?: Partial<Service> };
  openEditor: (svc: Service | null, preset?: Partial<Service>) => void;
  closeEditor: () => void;
  actionSvc: Service | null;
  setActionSvc: (svc: Service | null) => void;
  detailSvc: Service | null;
  setDetailSvc: (svc: Service | null) => void;
  shareSvc: Service | null;
  shareContext: SharePageContext | null;
  shareCreatorState: { open: boolean; preset: ShareCreatorPreset | null };
  setShareSvc: (svc: Service | null) => void;
  openShare: (svc: Service, ctx?: SharePageContext | null) => void;
  openNewShare: (preset?: ShareCreatorPreset | null) => void;
  closeShareCreator: () => void;
  openSharesManager: (serviceId?: string) => void;
  workspacePages: Record<string, SharePageContext>;
  setWorkspacePage: (svcId: string, page: SharePageContext | null) => void;
  installOpen: boolean;
  setInstallOpen: (v: boolean) => void;

  confirm: (opts: ConfirmOptions) => Promise<boolean>;
  confirmState: (ConfirmOptions & { open: boolean; resolve?: (v: boolean) => void }) | null;
  closeConfirm: (result: boolean) => void;
}

const KeywayContext = createContext<KeywayContextValue | null>(null);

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

function readThemePref(): ThemePref {
  return 'light';
}

function readMood(): MoodKey {
  const saved = localStorage.getItem('kw_mood');
  if (saved === 'mist' || saved === 'glacier' || saved === 'sunset' || saved === 'obsidian') return saved;
  return 'mist';
}

export function KeywayProvider({ children }: { children: React.ReactNode }) {
  const [tab, setTabRaw] = useState<TabKey>(resolveInitialTab);
  const [searchQuery, setSearchQuery] = useState('');
  const [themePref, setThemePrefRaw] = useState<ThemePref>(readThemePref);
  const [mood, setMoodRaw] = useState<MoodKey>(readMood);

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

  const failedFaviconsRef = useRef<Set<string>>(new Set());
  const sseRef = useRef<EventSource | null>(null);
  const lastWakeRef = useRef(0);

  const isDark = false;

  useEffect(() => {
    document.documentElement.classList.remove('dark');
    document.documentElement.setAttribute('data-theme', 'light');
    try {
      localStorage.setItem('kw_theme', 'light');
    } catch {
      // ignore
    }
  }, []);

  useEffect(() => {
    document.documentElement.setAttribute('data-mood', mood);
  }, [mood]);

  const setThemePref = useCallback((_p: ThemePref) => {
    setThemePrefRaw('light');
    try {
      localStorage.setItem('kw_theme', 'light');
    } catch {
      // ignore
    }
  }, []);

  const setMood = useCallback((m: MoodKey) => {
    setMoodRaw(m);
    localStorage.setItem('kw_mood', m);
  }, []);

  const activeServiceIdRef = useRef<string | null>(activeServiceId);
  activeServiceIdRef.current = activeServiceId;
  const suppressPopReopenUntilRef = useRef(0);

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
    const site = settings.site_title || boot.site_title || 'Keyway';
    document.title = `${svc.name} — ${site}`;
  }, [settings.site_title]);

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
    const site = settings.site_title || boot.site_title || 'Keyway';
    document.title = `控制台 — ${site}`;
  }, [settings.site_title]);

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
    const site = settings.site_title || boot.site_title || 'Keyway';
    document.title = `控制台 — ${site}`;
    window.scrollTo({ top: 0, behavior: 'instant' as ScrollBehavior });
  }, [settings.site_title]);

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
      setServices(data.services || []);
      if (data.health) setHealth(data.health);
    } catch (err: any) {
      toast.error(err.message || '加载服务失败');
    }
  }, []);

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

  // SSE + iOS foreground wake recovery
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

  useEffect(() => {
    connectSSE();
    clearBadge();

    // Check push subscription state for badge indicator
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

    const onKey = (e: KeyboardEvent) => {
      const tag = (e.target as HTMLElement)?.tagName || '';
      const typing = tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT';
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        setCmdOpen((v) => !v);
      } else if (!typing && e.key === '/' && !cmdOpen) {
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

    document.addEventListener('visibilitychange', onWake);
    window.addEventListener('focus', clearBadge);
    document.addEventListener('keydown', onKey);
    return () => {
      document.removeEventListener('visibilitychange', onWake);
      window.removeEventListener('focus', clearBadge);
      document.removeEventListener('keydown', onKey);
      sseRef.current?.close();
      sseRef.current = null;
    };
  }, [clearBadge, cmdOpen, connectSSE, refreshStats]);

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

  const setShareSvc = useCallback((svc: Service | null) => {
    if (!svc) {
      setShareCreatorState((prev) => ({ ...prev, open: false }));
      return;
    }
    setShareCreatorState({
      open: true,
      preset: {
        targetType: 'service',
        service: svc,
        context: null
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

  const openSharesManager = useCallback((serviceId?: string) => {
    setSharesServiceFilter(serviceId || '');
    setTab('shares');
  }, [setTab]);

  const shareSvc = shareCreatorState.open ? shareCreatorState.preset?.service ?? null : null;
  const shareContext = shareCreatorState.open ? shareCreatorState.preset?.context ?? null : null;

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

  const clearFaviconFail = useCallback((id: string) => {
    failedFaviconsRef.current.delete(id);
  }, []);
  const isFaviconFailed = useCallback((id: string) => failedFaviconsRef.current.has(id), []);
  const markFaviconFailed = useCallback((id: string) => {
    failedFaviconsRef.current.add(id);
  }, []);

  const value = useMemo<KeywayContextValue>(
    () => ({
      tab,
      setTab,
      searchQuery,
      setSearchQuery,
      activeServiceId,
      openServiceIds,
      workspaceFocused,
      setWorkspaceFocused,
      openApp,
      closeApp,
      themePref,
      setThemePref,
      isDark,
      mood,
      setMood,
      services,
      activeSharesCount,
      setActiveSharesCount,
      sharesRevision,
      bumpSharesRevision,
      sharesServiceFilter,
      setSharesServiceFilter,
      health,
      stats,
      settings,
      sseConnected,
      pushSubscribed,
      setPushSubscribed,
      reloadServices,
      refreshStats,
      probeHealth,
      probing,
      updateSettingsLocal,
      clearFaviconFail,
      isFaviconFailed,
      markFaviconFailed,
      cmdOpen,
      setCmdOpen,
      editorState,
      openEditor,
      closeEditor,
      actionSvc,
      setActionSvc,
      detailSvc,
      setDetailSvc,
      shareSvc,
      shareContext,
      shareCreatorState,
      setShareSvc,
      openShare,
      openNewShare,
      closeShareCreator,
      openSharesManager,
      workspacePages,
      setWorkspacePage,
      installOpen,
      setInstallOpen,
      confirm,
      confirmState,
      closeConfirm
    }),
    [
      tab, setTab, searchQuery, activeServiceId, openServiceIds, workspaceFocused, openApp, closeApp,
      themePref, setThemePref, isDark, mood, setMood,
      services, activeSharesCount, sharesRevision, bumpSharesRevision, sharesServiceFilter,
      health, stats, settings, sseConnected, pushSubscribed,
      reloadServices, refreshStats, probeHealth, probing, updateSettingsLocal,
      clearFaviconFail, isFaviconFailed, markFaviconFailed,
      cmdOpen, editorState, openEditor, closeEditor, actionSvc, detailSvc,
      shareSvc, shareContext, shareCreatorState, setShareSvc, openShare, openNewShare, closeShareCreator, openSharesManager, workspacePages, setWorkspacePage,
      installOpen, confirm, confirmState, closeConfirm
    ]
  );

  return <KeywayContext.Provider value={value}>{children}</KeywayContext.Provider>;
}

export function useKeyway(): KeywayContextValue {
  const ctx = useContext(KeywayContext);
  if (!ctx) throw new Error('useKeyway must be used within KeywayProvider');
  return ctx;
}

import { lazy, Suspense, useCallback, useEffect, useRef, useState } from 'react';
import { useDrag } from '@use-gesture/react';
import { Preloader } from './Spinner';
import { animate, motion, useMotionValue } from 'motion/react';
import {
  Check,
  ChevronDown,
  ChevronLeft,
  ExternalLink,
  Globe,
  LayoutGrid,
  Lock,
  Maximize2,
  Minimize2,
  MoreHorizontal,
  RefreshCw,
  Share2,
  Shield,
  Wifi
} from 'lucide-react';
import { serviceAccessMode, serviceProxyURL } from '../lib/api';
import { triggerHaptic } from '../lib/haptics';
import { accessModeMeta } from '../lib/icons';
import { useKeyway } from '../lib/store';
import type { AccessMode, Service, SharePageContext } from '../lib/types';

const PERM_GLYPH: Record<AccessMode, typeof Lock> = {
  private: Lock,
  lan: Wifi,
  lan_only: Shield,
  public: Globe
};
import {
  resolveNativeKind,
  type ChildNavState,
  type NativeAppKind
} from '../native-apps/types';
import { IOS_SPRING } from './native/NativePrimitives';
import { ServiceAvatar } from './ServiceAvatar';

// Lazy-loaded native tool views (zero bloat on initial console bundle)
const Pm2NativeView = lazy(() =>
  import('../native-apps/Pm2NativeView').then((m) => ({ default: m.Pm2NativeView }))
);
const ShipitNativeView = lazy(() =>
  import('../native-apps/ShipitNativeView').then((m) => ({ default: m.ShipitNativeView }))
);
const ReportsNativeView = lazy(() =>
  import('../native-apps/ReportsNativeView').then((m) => ({ default: m.ReportsNativeView }))
);

function NativeModuleFallback({ name }: { name: string }) {
  return (
    <div className="flex flex-1 flex-col items-center justify-center gap-2.5 bg-[var(--t-bg-canvas)] text-[var(--font-size-meta)] text-[var(--t-text-muted)]">
      <Preloader className="h-5 w-5" />
      <span>正在打开 {name}…</span>
    </div>
  );
}

function NativeModuleHost({
  kind,
  service,
  basePath,
  active,
  reloadTick,
  backSignal,
  onNavForService,
  onShareForService
}: {
  kind: Exclude<NativeAppKind, null>;
  service: Service;
  basePath: string;
  active: boolean;
  reloadTick: number;
  backSignal: number;
  onNavForService: (svcId: string, nav: ChildNavState) => void;
  onShareForService: (svc: Service, ctx: SharePageContext) => void;
}) {
  const onNavChange = useCallback(
    (nav: ChildNavState) => onNavForService(service.id, nav),
    [onNavForService, service.id]
  );
  const onRequestShare = useCallback(
    (path: string, title?: string) => onShareForService(service, { targetPath: path, pageTitle: title }),
    [onShareForService, service]
  );

  return (
    <Suspense fallback={<NativeModuleFallback name={service.name} />}>
      {kind === 'pm2' && (
        <Pm2NativeView
          service={service}
          basePath={basePath}
          active={active}
          reloadTick={reloadTick}
          backSignal={backSignal}
          onNavChange={onNavChange}
          onRequestShare={onRequestShare}
        />
      )}
      {kind === 'shipit' && (
        <ShipitNativeView
          service={service}
          basePath={basePath}
          active={active}
          reloadTick={reloadTick}
          backSignal={backSignal}
          onNavChange={onNavChange}
          onRequestShare={onRequestShare}
        />
      )}
      {kind === 'reports' && (
        <ReportsNativeView
          service={service}
          basePath={basePath}
          active={active}
          reloadTick={reloadTick}
          backSignal={backSignal}
          onNavChange={onNavChange}
          onRequestShare={onRequestShare}
        />
      )}
    </Suspense>
  );
}

function cleanShareSubpath(raw: string, svc: Service): string {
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

function extractIframeSubpath(frame: HTMLIFrameElement | null, svc: Service): string {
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

export function AppWorkspaceView() {
  const {
    services,
    activeServiceId,
    openServiceIds,
    closeApp,
    openApp,
    workspaceFocused,
    setWorkspaceFocused,
    setActionSvc,
    openShare,
    setWorkspacePage,
    setCmdOpen,
    isDark,
    mood,
    health
  } = useKeyway();

  const iframeRefs = useRef<Record<string, HTMLIFrameElement | null>>({});
  const switcherRef = useRef<HTMLDivElement | null>(null);
  const [loadedMap, setLoadedMap] = useState<Record<string, boolean>>({});
  const [reloadKeys, setReloadKeys] = useState<Record<string, number>>({});
  const [backSignals, setBackSignals] = useState<Record<string, number>>({});
  const [childNav, setChildNav] = useState<Record<string, ChildNavState>>({});
  const [switcherOpen, setSwitcherOpen] = useState(false);

  const activeSvc = services.find((s) => s.id === activeServiceId) || null;
  const openServices = openServiceIds
    .map((id) => services.find((s) => s.id === id))
    .filter((s): s is Service => Boolean(s));

  // Root-level left-edge interactive swipe-back to return to Keyway Apps list
  const rootDragX = useMotionValue(0);
  const edgeDragRef = useRef(false);
  const activeNav = activeSvc ? childNav[activeSvc.id] : undefined;

  const [isEdgeDragging, setIsEdgeDragging] = useState(false);

  useEffect(() => {
    rootDragX.set(0);
    setIsEdgeDragging(false);
  }, [activeServiceId, rootDragX]);

  const workspaceRef = useRef<HTMLDivElement | null>(null);
  useDrag(
    ({ movement: [mx], velocity: [vx], xy: [cx], initial: [ix], active, first, last, cancel }) => {
      // If child module has an active level-2 view, let child's NativePushLayer handle edge swipe
      if (first) {
        if (ix > 28 || activeNav?.canBack) {
          edgeDragRef.current = false;
          cancel();
          return;
        }
        edgeDragRef.current = true;
        setIsEdgeDragging(true);
      }
      if (!edgeDragRef.current) return;
      const clamped = Math.max(0, mx);
      if (active) {
        rootDragX.set(clamped);
      }
      if (last) {
        edgeDragRef.current = false;
        const w = window.innerWidth || 390;
        if (clamped > w * 0.28 || (vx > 0.45 && cx > 60)) {
          triggerHaptic('selection');
          setIsEdgeDragging(false);
          closeApp('apps');
        } else {
          animate(rootDragX, 0, {
            ...IOS_SPRING,
            onComplete: () => setIsEdgeDragging(false)
          });
        }
      }
    },
    {
      target: workspaceRef,
      axis: 'x',
      filterTaps: true,
      threshold: 10,
      pointer: { touch: true }
    }
  );

  const syncThemeToFrame = useCallback(
    (win: Window | null | undefined) => {
      if (!win) return;
      try {
        win.postMessage({ type: 'keyway:theme', dark: isDark, mood }, window.location.origin);
      } catch {
        // ignore cross-origin frames
      }
    },
    [isDark, mood]
  );

  useEffect(() => {
    for (const id of openServiceIds) {
      syncThemeToFrame(iframeRefs.current[id]?.contentWindow);
    }
  }, [syncThemeToFrame, openServiceIds]);

  useEffect(() => {
    setSwitcherOpen(false);
  }, [activeServiceId]);

  useEffect(() => {
    if (!switcherOpen) return;
    const onOutside = (e: MouseEvent) => {
      if (switcherRef.current && !switcherRef.current.contains(e.target as Node)) {
        setSwitcherOpen(false);
      }
    };
    document.addEventListener('mousedown', onOutside);
    return () => document.removeEventListener('mousedown', onOutside);
  }, [switcherOpen]);

  // Keep postMessage bridge intact for iframe-based external apps (design, etc.)
  useEffect(() => {
    const onMsg = (ev: MessageEvent) => {
      if (ev.origin !== window.location.origin) return;
      const data = ev.data;
      if (!data || typeof data !== 'object') return;

      let senderId: string | null = null;
      for (const id of openServiceIds) {
        if (iframeRefs.current[id]?.contentWindow === ev.source) {
          senderId = id;
          break;
        }
      }

      if (data.type === 'keyway:ready') {
        if (ev.source && 'postMessage' in ev.source) {
          syncThemeToFrame(ev.source as Window);
        }
        return;
      }
      if (data.type === 'keyway:open-home') {
        closeApp('apps');
        return;
      }
      if (data.type === 'keyway:open-cmd') {
        setCmdOpen(true);
        return;
      }
      if (data.type === 'keyway:nav' && senderId) {
        const senderSvc = services.find((s) => s.id === senderId);
        const rawPath = typeof data.path === 'string' ? data.path : '';
        const cleanedPath = senderSvc ? cleanShareSubpath(rawPath, senderSvc) : rawPath.trim();
        const nextTitle = typeof data.title === 'string' ? data.title : undefined;
        const nextSub = typeof data.subTitle === 'string' ? data.subTitle : undefined;
        setChildNav((prev) => ({
          ...prev,
          [senderId!]: {
            title: nextTitle,
            subTitle: nextSub,
            canBack: Boolean(data.canBack),
            backLabel: typeof data.backLabel === 'string' && data.backLabel ? data.backLabel : undefined,
            currentPath: cleanedPath || undefined
          }
        }));
        setWorkspacePage(
          senderId,
          cleanedPath ? { targetPath: cleanedPath, pageTitle: nextSub || nextTitle } : null
        );
        return;
      }
      if (data.type === 'keyway:share' && senderId) {
        const senderSvc = services.find((s) => s.id === senderId);
        if (!senderSvc || serviceAccessMode(senderSvc) === 'lan_only') return;
        const explicitPath = typeof data.path === 'string' ? cleanShareSubpath(data.path, senderSvc) : '';
        const fallbackPath =
          explicitPath ||
          childNav[senderId]?.currentPath ||
          extractIframeSubpath(iframeRefs.current[senderId], senderSvc);
        const explicitTitle = typeof data.title === 'string' ? data.title.trim() : '';
        const pageTitle = explicitTitle || childNav[senderId]?.subTitle || childNav[senderId]?.title;
        openShare(senderSvc, fallbackPath ? { targetPath: fallbackPath, pageTitle } : null);
      }
    };
    window.addEventListener('message', onMsg);
    return () => window.removeEventListener('message', onMsg);
  }, [openServiceIds, services, childNav, closeApp, setCmdOpen, openShare, setWorkspacePage, syncThemeToFrame]);

  const handleNativeNavChange = useCallback(
    (svcId: string, nav: ChildNavState) => {
      setChildNav((prev) => {
        const cur = prev[svcId];
        if (
          cur &&
          cur.title === nav.title &&
          cur.subTitle === nav.subTitle &&
          cur.canBack === nav.canBack &&
          cur.backLabel === nav.backLabel &&
          cur.currentPath === nav.currentPath
        ) {
          return prev;
        }
        return { ...prev, [svcId]: nav };
      });
      setWorkspacePage(
        svcId,
        nav.currentPath ? { targetPath: nav.currentPath, pageTitle: nav.subTitle || nav.title } : null
      );
    },
    [setWorkspacePage]
  );

  const handleReload = () => {
    if (!activeSvc) return;
    triggerHaptic('light');
    const nativeKind = resolveNativeKind(activeSvc);
    if (nativeKind) {
      setReloadKeys((prev) => ({ ...prev, [activeSvc.id]: (prev[activeSvc.id] || 0) + 1 }));
      return;
    }
    const frame = iframeRefs.current[activeSvc.id];
    setLoadedMap((prev) => ({ ...prev, [activeSvc.id]: false }));
    try {
      if (frame?.contentWindow) {
        frame.contentWindow.location.reload();
        return;
      }
    } catch {
      // fall back to remount
    }
    setReloadKeys((prev) => ({ ...prev, [activeSvc.id]: (prev[activeSvc.id] || 0) + 1 }));
  };

  const handleChildBack = () => {
    if (!activeSvc) return;
    triggerHaptic('selection');
    const nativeKind = resolveNativeKind(activeSvc);
    if (nativeKind) {
      setBackSignals((prev) => ({ ...prev, [activeSvc.id]: (prev[activeSvc.id] || 0) + 1 }));
      return;
    }
    const frame = iframeRefs.current[activeSvc.id];
    if (!frame?.contentWindow) return;
    try {
      frame.contentWindow.postMessage({ type: 'keyway:back' }, window.location.origin);
    } catch {
      // ignore
    }
  };

  const resolveShareContext = (svc: Service): SharePageContext | null => {
    const curNav = childNav[svc.id];
    const targetPath = curNav?.currentPath || extractIframeSubpath(iframeRefs.current[svc.id], svc);
    if (!targetPath) return null;
    return { targetPath, pageTitle: curNav?.subTitle || curNav?.title };
  };

  if (openServices.length === 0) return null;

  const nav = activeSvc ? childNav[activeSvc.id] : undefined;
  const activeNativeKind: NativeAppKind = activeSvc ? resolveNativeKind(activeSvc) : null;
  const activeSubpath = activeSvc ? nav?.currentPath || '' : '';
  const activeCanShare = activeSvc ? serviceAccessMode(activeSvc) !== 'lan_only' : false;
  const externalHref = activeSvc
    ? activeSubpath
      ? `${serviceProxyURL(activeSvc).replace(/\/+$/, '')}${activeSubpath.startsWith('/') ? activeSubpath : `/${activeSubpath}`}`
      : serviceProxyURL(activeSvc)
    : '#';
  const activeHealth = activeSvc ? health[activeSvc.id] : undefined;
  const isUp = activeHealth?.status === 'up';
  const isDown = activeHealth?.status === 'down';
  const hasMultiple = services.length > 1;

  return (
    <motion.div
      ref={workspaceRef}
      style={isEdgeDragging ? { x: rootDragX, touchAction: 'pan-y' } : { touchAction: 'pan-y' }}
      className={
        activeSvc
          ? 'fixed inset-0 z-50 flex flex-col overflow-hidden bg-[var(--t-bg-canvas)] lg:static lg:z-auto lg:h-[100dvh]'
          : 'hidden'
      }
      aria-hidden={!activeSvc}
    >
      {/* Clean Tactile Frosted Workspace Top Navigation Bar */}
      {activeSvc && (
        <header
          className="relative z-30 shrink-0 border-b border-[var(--t-border-subtle)] bg-[var(--color-bg-surface)]"
          style={{ paddingTop: 'calc(env(safe-area-inset-top, 0px) + 6px)' }}
        >
            <div className="flex h-12 items-center justify-between gap-2 px-3 lg:px-4">
              <div className="flex min-w-0 flex-1 items-center gap-2">
                {nav?.canBack ? (
                  <>
                    <button
                      type="button"
                      onClick={handleChildBack}
                      className="kw-btn-sec h-8 shrink-0 gap-0.5 rounded-[var(--radius-sm)] pr-2.5 pl-1.5 text-[var(--font-size-meta)] font-medium text-[var(--t-text-primary)]"
                    >
                      <ChevronLeft className="h-4 w-4 text-[var(--t-text-secondary)]" strokeWidth={2.1} />
                      <span>{nav.backLabel || '返回'}</span>
                    </button>
                    <button
                      type="button"
                      onClick={() => {
                        triggerHaptic('selection');
                        closeApp('apps');
                      }}
                      title="返回应用总览"
                      aria-label="返回应用总览"
                      className="kw-btn-ghost hidden h-8 px-2 text-[var(--font-size-meta)] lg:inline-flex"
                    >
                      <LayoutGrid className="h-3.5 w-3.5" />
                      <span>应用</span>
                    </button>
                  </>
                ) : (
                  <button
                    type="button"
                    onClick={() => {
                      triggerHaptic('selection');
                      closeApp('apps');
                    }}
                    title="返回应用总览"
                    aria-label="返回应用总览"
                    className="kw-btn-sec h-8 shrink-0 gap-0.5 rounded-[var(--radius-sm)] pr-2.5 pl-1.5 text-[var(--font-size-meta)] font-medium text-[var(--t-text-primary)] lg:kw-btn-ghost lg:border-transparent lg:bg-transparent lg:shadow-none"
                  >
                    <ChevronLeft className="h-4 w-4 text-[var(--t-text-secondary)]" strokeWidth={2.1} />
                    <span>应用</span>
                  </button>
                )}

                <span className="hidden h-3.5 w-px shrink-0 bg-[var(--t-border-subtle)] lg:block" aria-hidden="true" />

                {/* Service Identity & App Switcher */}
                <div ref={switcherRef} className="relative min-w-0 flex-1">
                  <button
                    type="button"
                    onClick={() => {
                      if (hasMultiple && !nav?.canBack && window.innerWidth < 1024) {
                        triggerHaptic('selection');
                        setSwitcherOpen((v) => !v);
                      }
                    }}
                    className="flex w-full min-w-0 items-center gap-2 rounded-[var(--radius-sm)] px-1.5 py-1 text-left transition-colors lg:cursor-default lg:px-1"
                    aria-expanded={switcherOpen}
                    aria-label="切换工作台应用"
                  >
                    {!nav?.canBack && <ServiceAvatar svc={activeSvc} size="xs" />}
                    <span className="min-w-0 truncate text-sm font-semibold tracking-tight text-[var(--t-text-primary)]">
                      {nav?.canBack && nav?.subTitle ? nav.subTitle : activeSvc.name}
                    </span>
                    {!nav?.canBack && (
                      <span
                        className={`h-1.5 w-1.5 shrink-0 rounded-full ${
                          isUp ? 'bg-emerald-500' : isDown ? 'bg-red-500' : 'bg-slate-400'
                        }`}
                      />
                    )}
                    {!nav?.canBack && (() => {
                      const mode = serviceAccessMode(activeSvc);
                      const meta = accessModeMeta(mode);
                      const PermIcon = PERM_GLYPH[mode];
                      return (
                        <span
                          className={`hidden h-5 shrink-0 items-center gap-1 rounded-full px-2 text-xs font-semibold leading-none sm:inline-flex ${meta.toneClass}`}
                          title={`${meta.label}：${meta.desc}`}
                        >
                          <PermIcon className="h-2.5 w-2.5 shrink-0" strokeWidth={2.25} />
                          <span>{meta.shortLabel}</span>
                        </span>
                      );
                    })()}
                    {hasMultiple && !nav?.canBack && (
                      <ChevronDown
                        className={`h-3.5 w-3.5 shrink-0 text-[var(--t-text-muted)] transition-transform lg:hidden ${
                          switcherOpen ? 'rotate-180' : ''
                        }`}
                      />
                    )}
                    {nav?.subTitle && !nav?.canBack && (
                      <span className="hidden truncate text-[var(--font-size-meta)] text-[var(--t-text-muted)] lg:inline">
                        / {nav.subTitle}
                      </span>
                    )}
                  </button>

                  {/* Mobile App Switcher Popover */}
                  {switcherOpen && (
                    <div className="kw-overlay absolute top-full left-0 z-50 mt-1.5 w-64 overflow-hidden rounded-[var(--radius-md)] p-1 lg:hidden">
                      <div className="px-2.5 py-1.5 text-xs font-medium text-[var(--t-text-muted)]">
                        切换应用
                      </div>
                      {services.map((svc) => {
                        const active = svc.id === activeSvc.id;
                        const h = health[svc.id];
                        const mode = serviceAccessMode(svc);
                        const meta = accessModeMeta(mode);
                        const PermIcon = PERM_GLYPH[mode];
                        return (
                          <button
                            key={svc.id}
                            type="button"
                            onClick={() => {
                              triggerHaptic('selection');
                              setSwitcherOpen(false);
                              openApp(svc);
                            }}
                            className={`flex w-full items-center gap-2 rounded-[var(--radius-sm)] px-2 py-2 text-left text-sm font-medium transition-colors ${
                              active
                                ? 'bg-[var(--t-bg-subtle)] text-[var(--t-text-primary)]'
                                : 'text-[var(--t-text-secondary)] active:bg-[var(--t-bg-subtle)]'
                            }`}
                          >
                            <ServiceAvatar svc={svc} size="xs" />
                            <span className="min-w-0 flex-1 truncate">{svc.name}</span>
                            <span
                              className={`inline-flex h-5 shrink-0 items-center gap-0.5 rounded-full px-1.5 text-xs font-semibold leading-none ${meta.toneClass}`}
                            >
                              <PermIcon className="h-2.5 w-2.5 shrink-0" strokeWidth={2.25} />
                              <span>{meta.shortLabel}</span>
                            </span>
                            {active ? (
                              <Check className="h-4 w-4 shrink-0 text-[var(--t-accent)]" />
                            ) : (
                              <span
                                className={`h-1.5 w-1.5 shrink-0 rounded-full ${
                                  h?.status === 'up'
                                    ? 'bg-emerald-500'
                                    : h?.status === 'down'
                                      ? 'bg-red-500'
                                      : 'bg-slate-400'
                                }`}
                              />
                            )}
                          </button>
                        );
                      })}
                    </div>
                  )}
                </div>
              </div>

              {/* Right Controls (Unified Tactile Toolbar) */}
              <div className="flex shrink-0 items-center gap-1">
                {activeCanShare && (
                  <button
                    type="button"
                    onClick={() => {
                      triggerHaptic('light');
                      openShare(activeSvc, resolveShareContext(activeSvc));
                    }}
                    title={activeSubpath ? '临时分享当前页面' : '临时分享当前应用'}
                    aria-label={activeSubpath ? '临时分享当前页面' : '临时分享当前应用'}
                    className={
                      activeSubpath
                        ? 'kw-btn-sec h-8 px-2.5 text-[var(--font-size-meta)]'
                        : 'kw-btn-ghost h-8 w-8'
                    }
                  >
                    <Share2 className="h-4 w-4" strokeWidth={1.9} />
                    {activeSubpath && <span className="hidden sm:inline">分享当前页</span>}
                  </button>
                )}

                <button
                  type="button"
                  onClick={handleReload}
                  title="刷新当前应用"
                  aria-label="刷新当前应用"
                  className="kw-btn-ghost hidden h-8 w-8 sm:inline-flex"
                >
                  <RefreshCw
                    className={`h-3.5 w-3.5 ${!activeNativeKind && !loadedMap[activeSvc.id] ? 'animate-spin' : ''}`}
                  />
                </button>

                <button
                  type="button"
                  onClick={() => setWorkspaceFocused(!workspaceFocused)}
                  title={workspaceFocused ? '显示左侧应用栏' : '专注全屏模式'}
                  aria-label={workspaceFocused ? '显示左侧应用栏' : '专注全屏模式'}
                  className="kw-btn-ghost hidden h-8 w-8 lg:inline-flex"
                >
                  {workspaceFocused ? <Minimize2 className="h-3.5 w-3.5" /> : <Maximize2 className="h-3.5 w-3.5" />}
                </button>

                <a
                  href={externalHref}
                  target="_blank"
                  rel="noopener noreferrer"
                  title={activeSubpath ? '在新标签页打开当前页面' : '在新标签页打开'}
                  aria-label="在新标签页打开"
                  className="kw-btn-ghost hidden h-8 w-8 sm:inline-flex"
                >
                  <ExternalLink className="h-3.5 w-3.5" />
                </a>

                <button
                  type="button"
                  onClick={() => {
                    triggerHaptic('selection');
                    setActionSvc(activeSvc);
                  }}
                  title="服务管理与分享设置"
                  aria-label="服务管理与分享设置"
                  className="kw-btn-ghost h-8 w-8"
                >
                  <MoreHorizontal className="h-4 w-4" strokeWidth={2} />
                </button>
              </div>
            </div>
          </header>
      )}

          {/* Keep-Alive Native + Iframe Host */}
          <div className="relative min-h-0 flex-1 isolate bg-[var(--t-bg-canvas)]">
            {openServices.map((svc) => {
              const isCurrent = svc.id === activeServiceId;
              const nativeKind = resolveNativeKind(svc);
              const basePath = serviceProxyURL(svc).replace(/\/+$/, '');
              const rk = reloadKeys[svc.id] || 0;
              const bs = backSignals[svc.id] || 0;

              if (nativeKind) {
                return (
                  <div
                    key={svc.id}
                    className={isCurrent ? 'absolute inset-0 flex flex-col' : 'hidden'}
                  >
                    <NativeModuleHost
                      kind={nativeKind}
                      service={svc}
                      basePath={basePath}
                      active={isCurrent}
                      reloadTick={rk}
                      backSignal={bs}
                      onNavForService={handleNativeNavChange}
                      onShareForService={openShare}
                    />
                  </div>
                );
              }

              // Generic Keep-Alive Iframe fallback for external / design / game apps
              const isLoaded = Boolean(loadedMap[svc.id]);
              const src = serviceProxyURL(svc);
              return (
                <div
                  key={`${svc.id}-${rk}`}
                  className={isCurrent ? 'absolute inset-0 flex flex-col' : 'hidden'}
                >
                  {!isLoaded && (
                    <div
                      aria-label={`正在加载 ${svc.name}`}
                      className="pointer-events-none absolute inset-x-0 top-0 z-20 h-0.5 overflow-hidden bg-[var(--t-bg-subtle)]"
                    >
                      <div className="h-full w-2/3 animate-pulse rounded-r-full bg-[var(--t-accent)]" />
                    </div>
                  )}
                  <iframe
                    ref={(el) => {
                      iframeRefs.current[svc.id] = el;
                    }}
                    src={src}
                    title={svc.name}
                    allow="clipboard-read; clipboard-write; fullscreen; microphone; camera; geolocation"
                    allowFullScreen
                    onLoad={(e) => {
                      setLoadedMap((prev) => ({ ...prev, [svc.id]: true }));
                      syncThemeToFrame(e.currentTarget.contentWindow);
                      const sub = extractIframeSubpath(e.currentTarget, svc);
                      if (sub) {
                        let pageTitle: string | undefined;
                        try {
                          pageTitle = e.currentTarget.contentDocument?.title || undefined;
                        } catch {
                          // ignore
                        }
                        setWorkspacePage(svc.id, { targetPath: sub, pageTitle });
                      }
                    }}
                    className="block h-full w-full flex-1 border-0 bg-[var(--t-bg-canvas)]"
                  />
                </div>
              );
            })}
          </div>
    </motion.div>
  );
}

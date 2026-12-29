import { Suspense, useCallback, useEffect, useRef, useState } from 'react';
import { useDrag } from '@use-gesture/react';
import { Preloader } from '../components/ui/Spinner';
import { animate, motion, useMotionValue } from 'motion/react';
import {
  Check,
  ChevronDown,
  ChevronLeft,
  ExternalLink,
  LayoutGrid,
  Maximize2,
  Minimize2,
  MoreHorizontal,
  RefreshCw,
  Share2
} from 'lucide-react';
import { serviceAccessMode, serviceProxyURL } from '../lib/api';
import { pushEscapeHandler } from '../lib/escapeStack';
import { triggerHaptic } from '../lib/haptics';
import { useGatewayData, useNavigation, useOverlayActions, useTelemetry } from '../lib/store';
import type { Service, SharePageContext } from '../lib/types';
import {
  cleanShareSubpath,
  extractIframeSubpath,
  parseChildMessage,
  postHostMessage
} from '../lib/workspaceBridge';
import { findNativeAdapter, type NativeAppAdapter } from '../native-apps/registry';
import type { ChildNavState } from '../native-apps/types';
import { IOS_SPRING } from '../components/ui/NativePrimitives';
import { ServiceAvatar } from '../components/service/ServiceAvatar';
import { AccessModeBadge } from '../components/service/ServiceBadges';

function NativeModuleFallback({ name }: { name: string }) {
  return (
    <div className="flex flex-1 flex-col items-center justify-center gap-2.5 bg-[var(--t-bg-canvas)] kw-text-meta text-[var(--t-text-muted)]">
      <Preloader className="h-5 w-5" />
      <span>正在打开 {name}…</span>
    </div>
  );
}

function NativeModuleHost({
  adapter,
  service,
  basePath,
  active,
  reloadTick,
  backSignal,
  onNavForService,
  onShareForService
}: {
  adapter: NativeAppAdapter;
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
  const Component = adapter.Component;

  return (
    <Suspense fallback={<NativeModuleFallback name={service.name} />}>
      <Component
        service={service}
        basePath={basePath}
        active={active}
        reloadTick={reloadTick}
        backSignal={backSignal}
        onNavChange={onNavChange}
        onRequestShare={onRequestShare}
      />
    </Suspense>
  );
}

export function AppWorkspaceView() {
  const { activeServiceId, openServiceIds, closeApp, openApp, workspaceFocused, setWorkspaceFocused } =
    useNavigation();
  const { services, workspacePages, setWorkspacePage } = useGatewayData();
  const { health } = useTelemetry();
  const { setActionSvc, openShare, setCmdOpen } = useOverlayActions();

  const iframeRefs = useRef<Record<string, HTMLIFrameElement | null>>({});
  const switcherRef = useRef<HTMLDivElement | null>(null);
  const switcherBtnRef = useRef<HTMLButtonElement | null>(null);
  const [loadedMap, setLoadedMap] = useState<Record<string, boolean>>({});
  const [reloadKeys, setReloadKeys] = useState<Record<string, number>>({});
  const [backSignals, setBackSignals] = useState<Record<string, number>>({});
  const [childNav, setChildNav] = useState<Record<string, ChildNavState>>({});
  const childNavRef = useRef(childNav);
  childNavRef.current = childNav;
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
      // If desktop viewport or child module has an active level-2 view, do not intercept swipe-back
      if (first) {
        if (window.innerWidth >= 1024 || ix > 28 || activeNav?.canBack) {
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
      pointer: { touch: true, capture: false }
    }
  );

  const syncThemeToFrame = useCallback((win: Window | null | undefined) => {
    postHostMessage(win, { type: 'keyway:theme', dark: false, mood: 'mist' });
  }, []);

  useEffect(() => {
    for (const id of openServiceIds) {
      syncThemeToFrame(iframeRefs.current[id]?.contentWindow);
    }
  }, [syncThemeToFrame, openServiceIds]);

  useEffect(() => {
    setSwitcherOpen(false);
  }, [activeServiceId]);

  // Evict stale per-session state when a keep-alive workspace session is closed
  useEffect(() => {
    const alive = new Set(openServiceIds);
    const prune = <T,>(prev: Record<string, T>): Record<string, T> => {
      let changed = false;
      const next: Record<string, T> = {};
      for (const k of Object.keys(prev)) {
        if (alive.has(k)) next[k] = prev[k];
        else changed = true;
      }
      return changed ? next : prev;
    };
    setLoadedMap(prune);
    setChildNav(prune);
    setReloadKeys(prune);
    setBackSignals(prune);
  }, [openServiceIds]);

  useEffect(() => {
    if (!switcherOpen) return;
    const onOutside = (e: PointerEvent) => {
      if (switcherRef.current && !switcherRef.current.contains(e.target as Node)) {
        setSwitcherOpen(false);
      }
    };
    const onBlur = () => {
      if (document.activeElement?.tagName === 'IFRAME') {
        setSwitcherOpen(false);
      }
    };
    const popEscape = pushEscapeHandler(() => {
      setSwitcherOpen(false);
      switcherBtnRef.current?.focus({ preventScroll: true });
    });
    document.addEventListener('pointerdown', onOutside);
    window.addEventListener('blur', onBlur);
    return () => {
      popEscape();
      document.removeEventListener('pointerdown', onOutside);
      window.removeEventListener('blur', onBlur);
    };
  }, [switcherOpen]);

  useEffect(() => {
    if (!activeServiceId || !workspaceFocused) return;
    return pushEscapeHandler(() => setWorkspaceFocused(false));
  }, [activeServiceId, workspaceFocused, setWorkspaceFocused]);

  // Keep postMessage bridge intact for iframe-based external apps (uses childNavRef so listener never churns)
  useEffect(() => {
    const onMsg = (ev: MessageEvent) => {
      if (ev.origin !== window.location.origin) return;
      const msg = parseChildMessage(ev.data);
      if (!msg) return;

      let senderId: string | null = null;
      for (const id of openServiceIds) {
        if (iframeRefs.current[id]?.contentWindow === ev.source) {
          senderId = id;
          break;
        }
      }

      switch (msg.type) {
        case 'keyway:ready':
          if (ev.source && 'postMessage' in ev.source) {
            syncThemeToFrame(ev.source as Window);
          }
          return;
        case 'keyway:open-home':
          closeApp('apps');
          return;
        case 'keyway:open-cmd':
          setCmdOpen(true);
          return;
        case 'keyway:nav': {
          if (!senderId) return;
          const senderSvc = services.find((s) => s.id === senderId);
          const rawPath = msg.path || '';
          const cleanedPath = senderSvc ? cleanShareSubpath(rawPath, senderSvc) : rawPath.trim();
          setChildNav((prev) => ({
            ...prev,
            [senderId!]: {
              title: msg.title,
              subTitle: msg.subTitle,
              canBack: Boolean(msg.canBack),
              backLabel: msg.backLabel,
              currentPath: cleanedPath || undefined
            }
          }));
          setWorkspacePage(
            senderId,
            cleanedPath ? { targetPath: cleanedPath, pageTitle: msg.subTitle || msg.title } : null
          );
          return;
        }
        case 'keyway:share': {
          if (!senderId) return;
          const senderSvc = services.find((s) => s.id === senderId);
          if (!senderSvc) return;
          const cur = childNavRef.current[senderId];
          const explicitPath = msg.path ? cleanShareSubpath(msg.path, senderSvc) : '';
          const fallbackPath =
            explicitPath ||
            cur?.currentPath ||
            extractIframeSubpath(iframeRefs.current[senderId], senderSvc);
          const explicitTitle = msg.title?.trim() || '';
          const pageTitle = explicitTitle || cur?.subTitle || cur?.title;
          openShare(senderSvc, fallbackPath ? { targetPath: fallbackPath, pageTitle } : null);
        }
      }
    };
    window.addEventListener('message', onMsg);
    return () => window.removeEventListener('message', onMsg);
  }, [openServiceIds, services, closeApp, setCmdOpen, openShare, setWorkspacePage, syncThemeToFrame]);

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
    if (findNativeAdapter(activeSvc)) {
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
    if (findNativeAdapter(activeSvc)) {
      setBackSignals((prev) => ({ ...prev, [activeSvc.id]: (prev[activeSvc.id] || 0) + 1 }));
      return;
    }
    postHostMessage(iframeRefs.current[activeSvc.id]?.contentWindow, { type: 'keyway:back' });
  };

  const resolveShareContext = (svc: Service): SharePageContext | null => {
    const curNav = childNav[svc.id];
    const trackedPage = workspacePages[svc.id];
    const liveIframePath = !curNav?.currentPath ? extractIframeSubpath(iframeRefs.current[svc.id], svc) : '';
    const targetPath = curNav?.currentPath || liveIframePath || trackedPage?.targetPath || '';
    if (!targetPath) return null;
    let liveTitle: string | undefined;
    if (liveIframePath) {
      try {
        liveTitle = iframeRefs.current[svc.id]?.contentDocument?.title || undefined;
      } catch {
        // ignore cross-origin
      }
    }
    return {
      targetPath,
      pageTitle: curNav?.subTitle || curNav?.title || liveTitle || trackedPage?.pageTitle
    };
  };

  if (openServices.length === 0) return null;

  const nav = activeSvc ? childNav[activeSvc.id] : undefined;
  const framePage = activeSvc ? workspacePages[activeSvc.id] : undefined;
  const activeAdapter = findNativeAdapter(activeSvc);
  const activeSubpath = activeSvc ? nav?.currentPath || framePage?.targetPath || '' : '';
  const activeSubTitle = nav?.subTitle || framePage?.pageTitle || '';
  const activeCanShare = Boolean(activeSvc);
  const externalHref = activeSvc
    ? activeSubpath
      ? `${serviceProxyURL(activeSvc).replace(/\/+$/, '')}${activeSubpath.startsWith('/') ? activeSubpath : `/${activeSubpath}`}`
      : serviceProxyURL(activeSvc)
    : '#';
  const activeHealth = activeSvc ? health[activeSvc.id] : undefined;
  const isUp = activeHealth?.status === 'up';
  const isDown = activeHealth?.status === 'down';
  const hasMultiple = services.length > 1;
  const canSwitchInHeader = hasMultiple && !nav?.canBack;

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
                      className="kw-btn-sec h-8 shrink-0 gap-0.5 rounded-[var(--radius-sm)] pr-2.5 pl-1.5 kw-text-meta font-medium text-[var(--t-text-primary)]"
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
                      className="kw-btn-ghost hidden h-8 px-2 kw-text-meta lg:inline-flex"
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
                    className="kw-btn-sec h-8 shrink-0 gap-0.5 rounded-[var(--radius-sm)] pr-2.5 pl-1.5 kw-text-meta font-medium text-[var(--t-text-primary)] lg:kw-btn-ghost lg:border-transparent lg:bg-transparent lg:shadow-none"
                  >
                    <ChevronLeft className="h-4 w-4 text-[var(--t-text-secondary)]" strokeWidth={2.1} />
                    <span>应用</span>
                  </button>
                )}

                <span className="hidden h-3.5 w-px shrink-0 bg-[var(--t-border-subtle)] lg:block" aria-hidden="true" />

                {/* Service Identity & App Switcher */}
                <div ref={switcherRef} className="relative min-w-0 flex-1">
                  {canSwitchInHeader ? (
                    <button
                      ref={switcherBtnRef}
                      type="button"
                      onClick={() => {
                        triggerHaptic('selection');
                        setSwitcherOpen((v) => !v);
                      }}
                      className="flex w-full min-w-0 cursor-pointer items-center gap-2 rounded-[var(--radius-sm)] px-1.5 py-1 text-left transition-colors hover:bg-[var(--color-bg-subtle)]"
                      aria-expanded={switcherOpen}
                      aria-label="切换工作台应用"
                    >
                      <ServiceAvatar svc={activeSvc} size="xs" />
                      <span className="min-w-0 max-w-44 truncate text-sm font-semibold tracking-tight text-[var(--t-text-primary)] sm:max-w-64">
                        {activeSvc.name}
                      </span>
                      <span
                        className={`h-1.5 w-1.5 shrink-0 rounded-full ${
                          isUp ? 'bg-emerald-500' : isDown ? 'bg-red-500' : 'bg-slate-400'
                        }`}
                      />
                      <span className="hidden shrink-0 sm:inline-flex">
                        <AccessModeBadge mode={serviceAccessMode(activeSvc)} size="xs" />
                      </span>
                      <ChevronDown
                        className={`h-3.5 w-3.5 shrink-0 text-[var(--t-text-muted)] transition-transform ${
                          switcherOpen ? 'rotate-180' : ''
                        }`}
                      />
                      {activeSubTitle && (
                        <span className="hidden min-w-0 flex-1 truncate kw-text-meta text-[var(--t-text-muted)] lg:inline">
                          / {activeSubTitle}
                        </span>
                      )}
                    </button>
                  ) : (
                    <div className="flex w-full min-w-0 items-center gap-2 px-1.5 py-1">
                      {!nav?.canBack && <ServiceAvatar svc={activeSvc} size="xs" />}
                      <span className="min-w-0 max-w-52 truncate text-sm font-semibold tracking-tight text-[var(--t-text-primary)] sm:max-w-72">
                        {nav?.canBack && activeSubTitle ? activeSubTitle : activeSvc.name}
                      </span>
                      {!nav?.canBack && (
                        <span
                          className={`h-1.5 w-1.5 shrink-0 rounded-full ${
                            isUp ? 'bg-emerald-500' : isDown ? 'bg-red-500' : 'bg-slate-400'
                          }`}
                        />
                      )}
                      {!nav?.canBack && (
                        <span className="hidden shrink-0 sm:inline-flex">
                          <AccessModeBadge mode={serviceAccessMode(activeSvc)} size="xs" />
                        </span>
                      )}
                      {activeSubTitle && !nav?.canBack && (
                        <span className="hidden min-w-0 flex-1 truncate kw-text-meta text-[var(--t-text-muted)] lg:inline">
                          / {activeSubTitle}
                        </span>
                      )}
                    </div>
                  )}

                  {/* App Switcher Popover (Mobile + Desktop Quick Switch) */}
                  {switcherOpen && (
                    <div className="kw-popover kw-scroll-clean absolute top-full left-0 z-50 mt-1.5 max-h-80 w-64 overflow-y-auto rounded-[var(--radius-md)] p-1">
                      <div className="px-2.5 py-1.5 text-xs font-medium text-[var(--t-text-muted)]">
                        切换应用
                      </div>
                      {services.map((svc) => {
                        const active = svc.id === activeSvc.id;
                        const h = health[svc.id];
                        return (
                          <button
                            key={svc.id}
                            type="button"
                            onClick={() => {
                              triggerHaptic('selection');
                              setSwitcherOpen(false);
                              openApp(svc);
                            }}
                            className={`flex w-full cursor-pointer items-center gap-2 rounded-[var(--radius-sm)] px-2 py-2 text-left text-sm font-medium transition-colors ${
                              active
                                ? 'bg-[var(--t-bg-subtle)] text-[var(--t-text-primary)]'
                                : 'text-[var(--t-text-secondary)] hover:bg-[var(--color-bg-canvas)] active:bg-[var(--t-bg-subtle)]'
                            }`}
                          >
                            <ServiceAvatar svc={svc} size="xs" />
                            <span className="min-w-0 flex-1 truncate">{svc.name}</span>
                            <AccessModeBadge mode={serviceAccessMode(svc)} size="xs" />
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
                    title={activeSubpath ? '对外分享当前页面' : '对外分享当前应用'}
                    aria-label={activeSubpath ? '对外分享当前页面' : '对外分享当前应用'}
                    className={
                      activeSubpath
                        ? 'kw-btn-sec h-8 rounded-full px-3.5 kw-text-meta'
                        : 'kw-btn-ghost h-8 w-8 rounded-full'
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
                    className={`h-3.5 w-3.5 ${!activeAdapter && !loadedMap[activeSvc.id] ? 'animate-spin' : ''}`}
                  />
                </button>

                <button
                  type="button"
                  onClick={() => setWorkspaceFocused(!workspaceFocused)}
                  title={workspaceFocused ? '退出专注模式 (Esc)' : '专注全屏模式'}
                  aria-label={workspaceFocused ? '退出专注模式' : '专注全屏模式'}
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
          <div
            className={`relative min-h-0 flex-1 isolate bg-[var(--t-bg-canvas)] ${
              isEdgeDragging ? 'pointer-events-none' : ''
            }`}
          >
            {openServices.map((svc) => {
              const isCurrent = svc.id === activeServiceId;
              const adapter = findNativeAdapter(svc);
              const basePath = serviceProxyURL(svc).replace(/\/+$/, '');
              const rk = reloadKeys[svc.id] || 0;
              const bs = backSignals[svc.id] || 0;

              if (adapter) {
                return (
                  <div
                    key={svc.id}
                    className={isCurrent ? 'absolute inset-0 flex flex-col' : 'hidden'}
                  >
                    <NativeModuleHost
                      adapter={adapter}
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
                      } else {
                        setWorkspacePage(svc.id, null);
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

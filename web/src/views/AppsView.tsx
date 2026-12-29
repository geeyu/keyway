import { useEffect, useMemo, useRef, useState } from 'react';
import {
  ChevronRight,
  Copy,
  ExternalLink,
  Globe,
  LayoutGrid,
  List,
  Lock,
  MoreHorizontal,
  Plus,
  Radar,
  RefreshCw,
  Share2,
  Shield,
  SlidersHorizontal,
  Smartphone,
  Sparkles,
  Wifi,
  X
} from 'lucide-react';
import {
  api,
  boot,
  copyText,
  lanOrigin,
  publicOrigin,
  serviceAccessMode,
  serviceProxyURL
} from '../lib/api';
import { triggerHaptic } from '../lib/haptics';
import { accessModeMeta } from '../lib/icons';
import { useKeyway } from '../lib/store';
import type { AccessMode, ListeningPort, Service } from '../lib/types';
import {
  InsetGroup,
  SpringSegmented,
  SwipeActionRow,
  type SwipeAction
} from '../components/native/NativePrimitives';
import { ServiceAvatar } from '../components/ServiceAvatar';

const PERM_GLYPH: Record<AccessMode, typeof Lock> = {
  private: Lock,
  lan: Wifi,
  lan_only: Shield,
  public: Globe
};

type ViewMode = 'grid' | 'table';

const ONBOARDING_STORAGE_KEY = 'keyway:onboarding-v1';

/**
 * Keyway v4.0 Precision Gateway Command Deck:
 * - Above-the-fold Hero Lifeline Header + sole high-contrast Cobalt CTA ("添加应用")
 * - Dual-View Desktop Mode: Compact Unified Grid (all 8 services above the fold, zero 1-card orphan rows)
 *   + Precision Route Table (aligned paths, targets, access mode, latency, quick actions)
 * - Semantic buttons (zero <article role="link">), >=28px desktop / >=44px mobile interactive targets.
 */
export function AppsView() {
  const {
    services,
    health,
    settings,
    probing,
    probeHealth,
    openEditor,
    openApp,
    openShare,
    setActionSvc,
    setInstallOpen,
    searchQuery,
    setSearchQuery
  } = useKeyway();

  const [category, setCategory] = useState('');
  const [viewMode, setViewMode] = useState<ViewMode>('grid');
  const [onboardingDismissed, setOnboardingDismissed] = useState<boolean>(() => {
    try {
      return typeof window !== 'undefined' && localStorage.getItem(ONBOARDING_STORAGE_KEY) === 'dismissed';
    } catch {
      return false;
    }
  });

  const handleDismissOnboarding = () => {
    triggerHaptic('selection');
    setOnboardingDismissed(true);
    try {
      localStorage.setItem(ONBOARDING_STORAGE_KEY, 'dismissed');
    } catch {
      // ignore storage errors
    }
  };

  const total = services.length;
  const up = services.filter((s) => health[s.id]?.status === 'up').length;
  const down = services.filter((s) => health[s.id]?.status === 'down').length;
  const hostDisplay = publicOrigin(settings).replace(/^https?:\/\//, '');

  const categories = useMemo(
    () => Array.from(new Set(services.map((s) => s.category || '未分类'))),
    [services]
  );

  const categoryCounts = useMemo(() => {
    const counts = new Map<string, number>();
    for (const s of services) {
      const cat = s.category || '未分类';
      counts.set(cat, (counts.get(cat) || 0) + 1);
    }
    return counts;
  }, [services]);

  const segmentOptions = useMemo(
    () => [
      { value: '', label: `全部 ${total}` },
      ...categories.map((c) => ({ value: c, label: `${c} ${categoryCounts.get(c) || 0}` }))
    ],
    [categories, categoryCounts, total]
  );

  const { flatList, grouped, matchCount } = useMemo(() => {
    const q = searchQuery.trim().toLowerCase();
    const filtered = services
      .filter((s) => {
        const cat = s.category || '未分类';
        if (category && cat !== category) return false;
        if (!q) return true;
        const am = accessModeMeta(serviceAccessMode(s));
        return [s.name, s.description, s.host, String(s.port), s.path, cat, am.key, am.label, am.badge]
          .join(' ')
          .toLowerCase()
          .includes(q);
      })
      .sort((a, b) => (Number(a.sort_order) || 0) - (Number(b.sort_order) || 0));

    const map = new Map<string, { name: string; items: Service[]; minOrder: number }>();
    for (const s of filtered) {
      const cat = s.category || '未分类';
      if (!map.has(cat)) map.set(cat, { name: cat, items: [], minOrder: Infinity });
      const g = map.get(cat)!;
      g.items.push(s);
      g.minOrder = Math.min(g.minOrder, Number(s.sort_order) || 0);
    }
    return {
      flatList: filtered,
      matchCount: filtered.length,
      grouped: Array.from(map.values()).sort((a, b) => a.minOrder - b.minOrder)
    };
  }, [services, searchQuery, category]);

  const hasFilter = Boolean(searchQuery.trim() || category);
  // Show unified above-the-fold grid when viewing <= 12 items (eliminates lonely 1-card rows)
  const useUnifiedGrid = !category && flatList.length <= 12;

  return (
    <div className="mx-auto w-full max-w-[var(--size-container-max)] px-4 pt-3 pb-2 lg:px-0 lg:pt-0 lg:pb-0">
      {/* Desktop Hero Command Deck (Single Focal Anchor) */}
      <section className="kw-surface mb-5 hidden items-center justify-between gap-4 rounded-[var(--radius-lg)] px-5 py-4 lg:flex">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2.5">
            <h1 className="text-xl font-semibold tracking-tight text-[var(--color-text-primary)]">
              应用
            </h1>
            {total > 0 && (
              <span
                className={`inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 font-mono text-xs font-semibold tabular ${
                  down > 0
                    ? 'border-red-600/30 bg-[var(--color-accent-danger-soft)] text-[var(--color-accent-danger)]'
                    : up > 0
                      ? 'border-emerald-700/25 bg-[var(--color-accent-ok-soft)] text-[var(--color-accent-ok)]'
                      : 'border-[var(--color-border-subtle)] bg-[var(--color-bg-subtle)] text-[var(--color-text-secondary)]'
                }`}
              >
                <span
                  className={`h-1.5 w-1.5 rounded-full ${
                    down > 0 ? 'bg-red-600' : up > 0 ? 'bg-emerald-600' : 'bg-slate-400'
                  }`}
                />
                <span>
                  {down > 0
                    ? `${up}/${total} 在线 · ${down} 项离线`
                    : up === total
                      ? `${up}/${total} 全部在线`
                      : `${total} 项服务`}
                </span>
              </span>
            )}
            {hasFilter && (
              <span className="rounded-full bg-[var(--color-accent-primary-soft)] px-2.5 py-0.5 font-mono text-xs font-medium text-[var(--color-accent-primary)] tabular">
                已筛选 {matchCount}/{total}
              </span>
            )}
          </div>
          <p className="mt-1 truncate kw-text-meta text-[var(--color-text-secondary)]">
            {hostDisplay.includes(`:${boot.port}`) ? (
              <span className="font-mono">监听 {hostDisplay}</span>
            ) : (
              <>
                <span className="font-mono">{hostDisplay}</span>
                <span className="mx-1.5 text-[var(--color-border-strong)]">/</span>
                <span>监听 :{boot.port}</span>
              </>
            )}
          </p>
        </div>

        <div className="flex shrink-0 items-center gap-2">
          {total > 0 && (
            <button
              type="button"
              onClick={() => {
                triggerHaptic('light');
                void probeHealth();
              }}
              disabled={probing}
              className="kw-btn-sec h-9 rounded-full px-4 text-sm"
            >
              <RefreshCw className={`h-3.5 w-3.5 ${probing ? 'animate-spin' : ''}`} />
              <span>探测健康</span>
            </button>
          )}
          <button
            type="button"
            onClick={() => {
              triggerHaptic('selection');
              openEditor(null);
            }}
            className="kw-btn-primary h-9 rounded-full px-4 text-sm"
          >
            <Plus className="h-4 w-4" strokeWidth={2.2} />
            <span>添加应用</span>
          </button>
        </div>
      </section>

      {/* Filter & Dual-View Toolbar (Single-row Liquid Glass Pill Rail on both mobile & desktop) */}
      {total > 0 && (
        <div className="mb-4 flex items-center justify-between gap-3 lg:mb-5">
          {categories.length > 1 ? (
            <div className="no-scrollbar max-w-full flex-1 overflow-x-auto lg:flex-initial">
              <SpringSegmented
                options={segmentOptions}
                value={category}
                onChange={setCategory}
                layoutId="kw-apps-category"
                ariaLabel="按分类筛选"
                className="w-full lg:w-auto"
              />
            </div>
          ) : (
            <div />
          )}

          <div className="hidden lg:block">
            <SpringSegmented<ViewMode>
              value={viewMode}
              onChange={setViewMode}
              ariaLabel="切换展示视图"
              options={[
                {
                  value: 'grid',
                  label: (
                    <span className="inline-flex items-center gap-1.5">
                      <LayoutGrid className="h-3.5 w-3.5" />
                      <span>卡片网格</span>
                    </span>
                  )
                },
                {
                  value: 'table',
                  label: (
                    <span className="inline-flex items-center gap-1.5">
                      <List className="h-3.5 w-3.5" />
                      <span>精密路由表</span>
                    </span>
                  )
                }
              ]}
            />
          </div>
        </div>
      )}

      {/* Main Content States */}
      {total === 0 ? (
        <div className="space-y-4">
          {!onboardingDismissed && (
            <FirstRunOnboardingCard
              onAddService={() => {
                triggerHaptic('selection');
                openEditor(null);
              }}
              onOpenInstall={() => {
                triggerHaptic('selection');
                setInstallOpen(true);
              }}
              onDismiss={handleDismissOnboarding}
            />
          )}
          <EmptyHero onOpenEditor={(preset) => openEditor(null, preset)} />
        </div>
      ) : flatList.length === 0 ? (
        <div className="kw-surface rounded-[var(--radius-lg)] px-6 py-12 text-center">
          <div className="text-base font-semibold text-[var(--color-text-primary)]">
            {searchQuery.trim() ? `没有匹配「${searchQuery.trim()}」的应用` : '当前分类下暂无应用'}
          </div>
          <p className="mt-1.5 kw-text-meta text-[var(--color-text-secondary)]">
            可清除筛选条件查看全部 {total} 项应用。
          </p>
          <button
            type="button"
            onClick={() => {
              triggerHaptic('selection');
              setSearchQuery('');
              setCategory('');
            }}
            className="kw-btn-primary mt-4 h-9 px-4 text-sm"
          >
            清除筛选
          </button>
        </div>
      ) : (
        <>
          {/* Mobile (< lg): Native Inset Grouped List with Left-Swipe Actions & 44px+ Touch Targets */}
          <div className="lg:hidden">
            {grouped.map((group) => (
              <InsetGroup
                key={group.name}
                header={categories.length > 1 ? group.name : undefined}
                headerRight={categories.length > 1 ? `${group.items.length} 项` : undefined}
              >
                {group.items.map((svc) => {
                  const h = health[svc.id];
                  const isUp = h?.status === 'up';
                  const isDown = h?.status === 'down';
                  const mode = serviceAccessMode(svc);
                  const meta = accessModeMeta(mode);
                  const PermIcon = PERM_GLYPH[mode];

                  const swipeActions: SwipeAction[] = [
                    {
                      key: 'share',
                      label: '分享',
                      tone: 'primary' as const,
                      icon: <Share2 className="h-4 w-4" />,
                      onAction: () => openShare(svc)
                    },
                    {
                      key: 'manage',
                      label: '管理',
                      tone: 'neutral' as const,
                      icon: <SlidersHorizontal className="h-4 w-4" />,
                      onAction: () => setActionSvc(svc)
                    }
                  ];

                  return (
                    <SwipeActionRow
                      key={svc.id}
                      actions={swipeActions}
                      onPress={() => {
                        triggerHaptic('selection');
                        openApp(svc);
                      }}
                    >
                      <div className="flex min-h-16 w-full items-center gap-3 px-4 py-3 text-left">
                        <ServiceAvatar svc={svc} size="sm" />
                        <div className="min-w-0 flex-1">
                          <div className="flex items-center justify-between gap-2">
                            <span className="truncate text-sm font-semibold tracking-tight text-[var(--color-text-primary)]">
                              {svc.name}
                            </span>
                            <span
                              className={`inline-flex shrink-0 items-center gap-1 rounded-full px-2 py-0.5 font-mono text-xs font-semibold tabular ${
                                isUp
                                  ? 'bg-[var(--color-accent-ok-soft)] text-[var(--color-accent-ok)]'
                                  : isDown
                                    ? 'bg-[var(--color-accent-danger-soft)] text-[var(--color-accent-danger)]'
                                    : 'bg-[var(--color-bg-subtle)] text-[var(--color-text-muted)]'
                              }`}
                            >
                              <span
                                className={`h-1.5 w-1.5 rounded-full ${
                                  isUp ? 'bg-emerald-600' : isDown ? 'bg-red-600' : 'bg-slate-400'
                                }`}
                              />
                              <span>
                                {isUp
                                  ? (h?.latency_ms ?? 0) < 1
                                    ? '<1ms'
                                    : `${h?.latency_ms}ms`
                                  : isDown
                                    ? '离线'
                                    : '待测'}
                              </span>
                            </span>
                          </div>
                          <div className="mt-1 flex items-center gap-1.5">
                            <span
                              className={`inline-flex h-5 shrink-0 items-center gap-1 rounded-full px-2 text-xs font-medium leading-none whitespace-nowrap ${meta.toneClass}`}
                            >
                              <PermIcon className="h-2.5 w-2.5 shrink-0" strokeWidth={1.9} />
                              <span>{meta.shortLabel}</span>
                            </span>
                            <span className="min-w-0 flex-1 truncate text-xs text-[var(--color-text-secondary)]">
                              {svc.description || serviceProxyURL(svc)}
                            </span>
                          </div>
                        </div>
                        <ChevronRight className="h-4 w-4 shrink-0 text-[var(--color-text-muted)] opacity-60" />
                      </div>
                    </SwipeActionRow>
                  );
                })}
              </InsetGroup>
            ))}
            <p className="px-1 text-center text-xs text-[var(--color-text-muted)]">
              左滑列表项可快速分享或管理
            </p>
          </div>

          {/* Desktop (>= lg): Precision Unified Above-the-Fold Grid OR Precision Route Table */}
          <div className="hidden lg:block">
            {viewMode === 'table' ? (
              <div className="kw-surface overflow-x-auto rounded-[var(--radius-lg)]">
                <table className="kw-table">
                  <thead>
                    <tr>
                      <th>服务</th>
                      <th>网关路径</th>
                      <th>后端目标</th>
                      <th>分类</th>
                      <th>访问策略</th>
                      <th>状态延迟</th>
                      <th className="text-right">操作</th>
                    </tr>
                  </thead>
                  <tbody>
                    {flatList.map((svc) => {
                      const h = health[svc.id];
                      const isUp = h?.status === 'up';
                      const isDown = h?.status === 'down';
                      const mode = serviceAccessMode(svc);
                      const meta = accessModeMeta(mode);
                      const PermIcon = PERM_GLYPH[mode];
                      const proxyPath = serviceProxyURL(svc);
                      const lan = lanOrigin(settings);
                      const preferredURL =
                        mode === 'lan_only' && lan ? lan + proxyPath : publicOrigin(settings) + proxyPath;
                      return (
                        <tr key={svc.id}>
                          <td>
                            <button
                              type="button"
                              onClick={() => openApp(svc)}
                              className="flex min-w-0 max-w-xs cursor-pointer items-center gap-2.5 text-left"
                            >
                              <ServiceAvatar svc={svc} size="xs" />
                              <span className="truncate font-semibold text-[var(--color-text-primary)] hover:text-[var(--color-accent-primary)]">
                                {svc.name}
                              </span>
                            </button>
                          </td>
                          <td className="font-mono text-xs text-[var(--color-text-secondary)]">
                            {proxyPath}
                          </td>
                          <td className="font-mono text-xs text-[var(--color-text-muted)] tabular">
                            {svc.scheme === 'static'
                              ? `static · ${svc.backend_path || '/'}`
                              : `${svc.host}:${svc.port}`}
                          </td>
                          <td className="kw-text-meta text-[var(--color-text-secondary)]">
                            {svc.category || '未分类'}
                          </td>
                          <td>
                            <span
                              className={`inline-flex h-6 items-center gap-1 rounded-full px-2 text-xs font-medium leading-none whitespace-nowrap ${meta.toneClass}`}
                            >
                              <PermIcon className="h-3 w-3 shrink-0" strokeWidth={1.9} />
                              <span>{meta.shortLabel}</span>
                            </span>
                          </td>
                          <td>
                            <span
                              className={`inline-flex items-center gap-1.5 rounded-full px-2 py-0.5 font-mono text-xs font-medium tabular ${
                                isUp
                                  ? 'bg-[var(--color-accent-ok-soft)] text-[var(--color-accent-ok)]'
                                  : isDown
                                    ? 'bg-[var(--color-accent-danger-soft)] text-[var(--color-accent-danger)]'
                                    : 'bg-[var(--color-bg-subtle)] text-[var(--color-text-muted)]'
                              }`}
                            >
                              <span
                                className={`h-1.5 w-1.5 rounded-full ${
                                  isUp ? 'bg-emerald-600' : isDown ? 'bg-red-600' : 'bg-slate-400'
                                }`}
                              />
                              <span>
                                {isUp
                                  ? (h?.latency_ms ?? 0) < 1
                                    ? '<1ms'
                                    : `${h?.latency_ms}ms`
                                  : isDown
                                    ? '离线'
                                    : '待测'}
                              </span>
                            </span>
                          </td>
                          <td>
                            <div className="flex items-center justify-end gap-1">
                              <button
                                type="button"
                                onClick={() => openApp(svc)}
                                className="kw-btn-sec h-8 rounded-full px-3 text-xs"
                              >
                                打开
                              </button>
                              <button
                                type="button"
                                onClick={() => void copyText(preferredURL, `已复制 ${svc.name} 链接`)}
                                aria-label={`复制 ${svc.name} 链接`}
                                title="复制访问链接"
                                className="kw-btn-ghost h-8 w-8 rounded-full"
                              >
                                <Copy className="h-3.5 w-3.5" />
                              </button>
                              <button
                                type="button"
                                onClick={() => openShare(svc)}
                                aria-label={`对外分享 ${svc.name}`}
                                title="对外分享 /s/"
                                className="kw-btn-ghost h-8 w-8 rounded-full"
                              >
                                <Share2 className="h-3.5 w-3.5" />
                              </button>
                              <a
                                href={proxyPath}
                                target="_blank"
                                rel="noopener noreferrer"
                                aria-label={`在新标签页打开 ${svc.name}`}
                                title="新标签页打开"
                                className="kw-btn-ghost h-8 w-8 rounded-full"
                              >
                                <ExternalLink className="h-3.5 w-3.5" />
                              </a>
                              <button
                                type="button"
                                onClick={() => setActionSvc(svc)}
                                aria-label={`${svc.name} 更多操作`}
                                title="更多管理"
                                className="kw-btn-ghost h-8 w-8 rounded-full"
                              >
                                <MoreHorizontal className="h-4 w-4" />
                              </button>
                            </div>
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
            ) : useUnifiedGrid ? (
              <div className="kw-apps-grid">
                {flatList.map((svc) => (
                  <ServiceCard
                    key={svc.id}
                    svc={svc}
                    health={health[svc.id]}
                    settings={settings}
                    onOpen={() => openApp(svc)}
                    onShare={() => openShare(svc)}
                    onMore={() => setActionSvc(svc)}
                  />
                ))}
              </div>
            ) : (
              <div className="space-y-6">
                {grouped.map((group) => (
                  <section key={group.name} className="space-y-2.5">
                    {categories.length > 1 && (
                      <div className="flex items-center gap-2">
                        <h2 className="kw-text-meta font-semibold text-[var(--color-text-secondary)]">
                          {group.name}
                        </h2>
                        <span className="font-mono text-xs text-[var(--color-text-muted)] tabular">
                          {group.items.length}
                        </span>
                      </div>
                    )}
                    <div className="kw-apps-grid">
                      {group.items.map((svc) => (
                        <ServiceCard
                          key={svc.id}
                          svc={svc}
                          health={health[svc.id]}
                          settings={settings}
                          onOpen={() => openApp(svc)}
                          onShare={() => openShare(svc)}
                          onMore={() => setActionSvc(svc)}
                        />
                      ))}
                    </div>
                  </section>
                ))}
              </div>
            )}
          </div>
        </>
      )}
    </div>
  );
}

function ServiceCard({
  svc,
  health,
  settings,
  onOpen,
  onShare,
  onMore
}: {
  svc: Service;
  health?: { status: string; latency_ms?: number };
  settings: { public_origin?: string };
  onOpen: () => void;
  onShare: () => void;
  onMore: () => void;
}) {
  const holdTimer = useRef<number | null>(null);
  const longPressed = useRef(false);

  const mode = serviceAccessMode(svc);
  const meta = accessModeMeta(mode);
  const PermIcon = PERM_GLYPH[mode];
  const proxyPath = serviceProxyURL(svc);
  const lan = lanOrigin(settings);
  const preferredURL = mode === 'lan_only' && lan ? lan + proxyPath : publicOrigin(settings) + proxyPath;

  const isUp = health?.status === 'up';
  const isDown = health?.status === 'down';

  const startHold = () => {
    longPressed.current = false;
    holdTimer.current = window.setTimeout(() => {
      longPressed.current = true;
      triggerHaptic('medium');
      onMore();
    }, 460);
  };

  const cancelHold = () => {
    if (holdTimer.current !== null) {
      clearTimeout(holdTimer.current);
      holdTimer.current = null;
    }
  };

  const handleOpen = () => {
    if (longPressed.current) {
      longPressed.current = false;
      return;
    }
    onOpen();
  };

  return (
    <article
      onContextMenu={(e) => {
        e.preventDefault();
        onMore();
      }}
      className="kw-card-interactive group relative flex flex-col justify-between rounded-[var(--radius-md)] p-4"
    >
      {/* Top Row: Full-width Semantic Open Button (zero right-side icons competing with service name & path) */}
      <button
        type="button"
        onTouchStart={startHold}
        onTouchEnd={cancelHold}
        onTouchMove={cancelHold}
        onTouchCancel={cancelHold}
        onClick={handleOpen}
        aria-label={`打开应用 ${svc.name}`}
        className="kw-stretched-trigger flex w-full min-w-0 cursor-pointer items-center gap-3 text-left"
      >
        <ServiceAvatar svc={svc} size="md" />
        <div className="min-w-0 flex-1">
          <div className="truncate text-sm font-semibold tracking-tight text-[var(--color-text-primary)] transition-colors group-hover:text-[var(--color-accent-primary)]">
            {svc.name}
          </div>
          <div className="mt-0.5 truncate font-mono text-xs text-[var(--color-text-muted)]">
            {proxyPath}
          </div>
        </div>
      </button>

      {/* Description: Uniform 2-line block prevents awkward single-line truncation */}
      <p className="kw-card-desc mt-3 kw-text-meta text-[var(--color-text-secondary)]">
        {svc.description ||
          (svc.scheme === 'static' ? `静态托管 · ${svc.backend_path || '/'}` : `${svc.host}:${svc.port}`)}
      </p>

      {/* Footer: Left = Status + Access Strategy, Right = Always-accessible Copy & More */}
      <div className="mt-3.5 flex items-center justify-between gap-2 border-t border-[var(--color-border-subtle)] pt-3">
        <div className="flex min-w-0 items-center gap-1.5">
          <span
            className={`inline-flex shrink-0 items-center gap-1.5 rounded-full px-2 py-0.5 font-mono text-xs font-medium tabular ${
              isUp
                ? 'bg-[var(--color-accent-ok-soft)] text-[var(--color-accent-ok)]'
                : isDown
                  ? 'bg-[var(--color-accent-danger-soft)] text-[var(--color-accent-danger)]'
                  : 'bg-[var(--color-bg-subtle)] text-[var(--color-text-muted)]'
            }`}
          >
            <span
              className={`h-1.5 w-1.5 rounded-full ${
                isUp ? 'bg-emerald-600' : isDown ? 'bg-red-600' : 'bg-slate-400'
              }`}
            />
            <span>
              {isUp
                ? (health?.latency_ms ?? 0) < 1
                  ? '<1ms'
                  : `${health?.latency_ms}ms`
                : isDown
                  ? '离线'
                  : '待测'}
            </span>
          </span>

          <span
            className={`inline-flex h-5.5 shrink-0 items-center gap-1 rounded-full px-2 text-xs font-medium leading-none whitespace-nowrap ${meta.toneClass}`}
            title={`${meta.label}：${meta.desc}`}
          >
            <PermIcon className="h-3 w-3 shrink-0" strokeWidth={1.9} />
            <span>{meta.shortLabel}</span>
          </span>
        </div>

        <div className="relative z-10 flex shrink-0 items-center gap-0.5">
          <button
            type="button"
            onClick={() => void copyText(preferredURL, `已复制 ${svc.name} 链接`)}
            aria-label={`复制 ${svc.name} 访问地址`}
            title="复制访问链接"
            className="kw-btn-ghost h-8 w-8 rounded-full opacity-75 transition-opacity group-hover:opacity-100"
          >
            <Copy className="h-3.5 w-3.5" />
          </button>
          <button
            type="button"
            onClick={onShare}
            aria-label={`对外分享 ${svc.name}`}
            title="对外分享 /s/"
            className="kw-btn-ghost h-8 w-8 rounded-full opacity-75 transition-opacity group-hover:opacity-100"
          >
            <Share2 className="h-3.5 w-3.5" />
          </button>
          <button
            type="button"
            onClick={onMore}
            aria-label={`${svc.name} 更多操作`}
            title="服务管理"
            className="kw-btn-ghost h-8 w-8 rounded-full opacity-80 transition-opacity group-hover:opacity-100"
          >
            <MoreHorizontal className="h-4 w-4" />
          </button>
        </div>
      </div>
    </article>
  );
}

function FirstRunOnboardingCard({
  onAddService,
  onOpenInstall,
  onDismiss
}: {
  onAddService: () => void;
  onOpenInstall: () => void;
  onDismiss: () => void;
}) {
  return (
    <section
      aria-label="快速上手引导"
      className="kw-surface rounded-[var(--radius-lg)] p-5 lg:p-6"
    >
      <div className="flex items-start justify-between gap-3">
        <div className="flex min-w-0 items-center gap-2.5">
          <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-[var(--radius-sm)] bg-[var(--color-accent-primary-soft)] text-[var(--color-accent-primary)]">
            <Sparkles className="h-4 w-4" />
          </span>
          <h2 className="text-base font-semibold tracking-tight text-[var(--color-text-primary)]">
            欢迎使用 Keyway · 3 步快速上手
          </h2>
        </div>
        <button
          type="button"
          onClick={onDismiss}
          aria-label="收起新手引导"
          title="不再显示"
          className="kw-btn-ghost h-8 w-8 shrink-0 rounded-full text-[var(--color-text-muted)]"
        >
          <X className="h-4 w-4" />
        </button>
      </div>

      <div className="mt-4 grid grid-cols-1 gap-3 lg:grid-cols-3">
        {/* Step 1 */}
        <div className="flex flex-col justify-between gap-3.5 rounded-[var(--radius-md)] border border-[var(--color-border-subtle)] bg-[var(--color-bg-canvas)]/75 p-4">
          <div>
            <div className="flex items-center gap-2">
              <span className="flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-[var(--color-accent-primary)] text-xs font-semibold text-[var(--color-text-on-accent)] tabular">
                1
              </span>
              <h3 className="text-sm font-semibold text-[var(--color-text-primary)]">
                挂载第一个服务
              </h3>
            </div>
            <p className="mt-1.5 text-xs leading-relaxed text-[var(--color-text-secondary)]">
              自动扫描本机监听端口或手动填写内网地址，即刻纳入统一网关保护。
            </p>
          </div>
          <button
            type="button"
            onClick={onAddService}
            className="kw-btn-primary h-9 w-full rounded-full px-3.5 text-xs sm:w-auto sm:self-start"
          >
            <Plus className="h-3.5 w-3.5" strokeWidth={2.2} />
            <span>添加应用 / 扫描本机端口</span>
          </button>
        </div>

        {/* Step 2 */}
        <div className="flex flex-col justify-between gap-3.5 rounded-[var(--radius-md)] border border-[var(--color-border-subtle)] bg-[var(--color-bg-canvas)]/75 p-4">
          <div>
            <div className="flex items-center gap-2">
              <span className="flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-[var(--color-bg-subtle)] text-xs font-semibold text-[var(--color-text-primary)] tabular">
                2
              </span>
              <h3 className="text-sm font-semibold text-[var(--color-text-primary)]">
                配置远程访问（无公网也能用）
              </h3>
            </div>
            <p className="mt-1.5 text-xs leading-relaxed text-[var(--color-text-secondary)]">
              内网直连 / Tailscale Serve 自动 HTTPS / 节点小宝 / Cloudflare Tunnel
            </p>
          </div>
          <div className="inline-flex items-center gap-1.5 text-xs text-[var(--color-text-muted)]">
            <Globe className="h-3.5 w-3.5 shrink-0 text-[var(--color-accent-primary)]" />
            <span>可在「我的 → 网关与域名设置」中随时调整</span>
          </div>
        </div>

        {/* Step 3 */}
        <div className="flex flex-col justify-between gap-3.5 rounded-[var(--radius-md)] border border-[var(--color-border-subtle)] bg-[var(--color-bg-canvas)]/75 p-4">
          <div>
            <div className="flex items-center gap-2">
              <span className="flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-[var(--color-bg-subtle)] text-xs font-semibold text-[var(--color-text-primary)] tabular">
                3
              </span>
              <h3 className="text-sm font-semibold text-[var(--color-text-primary)]">
                装到手机桌面
              </h3>
            </div>
            <p className="mt-1.5 text-xs leading-relaxed text-[var(--color-text-secondary)]">
              手机扫码即可打开，添加到主屏幕后支持全屏运行与系统推送通知。
            </p>
          </div>
          <button
            type="button"
            onClick={onOpenInstall}
            className="kw-btn-sec h-9 w-full rounded-full px-3.5 text-xs sm:w-auto sm:self-start"
          >
            <Smartphone className="h-3.5 w-3.5" />
            <span>扫码装到手机</span>
          </button>
        </div>
      </div>
    </section>
  );
}

function EmptyHero({ onOpenEditor }: { onOpenEditor: (preset?: Partial<Service>) => void }) {
  const [ports, setPorts] = useState<ListeningPort[]>([]);

  useEffect(() => {
    api<{ ports?: ListeningPort[] }>('/_/api/system/ports')
      .then((res) => setPorts((res.ports || []).filter((p) => !p.registered).slice(0, 6)))
      .catch(() => setPorts([]));
  }, []);

  return (
    <div className="kw-surface rounded-[var(--radius-lg)] p-6">
      <div className="max-w-xl">
        <h2 className="text-base font-semibold tracking-tight text-[var(--color-text-primary)]">
          接入你的第一个本地或内网服务
        </h2>
        <p className="mt-1.5 text-sm leading-relaxed text-[var(--color-text-secondary)]">
          输入端口号或粘贴内网地址即可经由网关安全访问，支持统一身份鉴权、临时访客分享与系统推送。
        </p>

        {ports.length > 0 && (
          <div className="mt-4 space-y-2">
            <div className="flex items-center gap-1.5 text-xs font-medium text-[var(--color-text-muted)]">
              <Radar className="h-3.5 w-3.5 text-[var(--color-accent-primary)]" />
              <span>检测到运行中的端口，点击直接带入</span>
            </div>
            <div
              className={`no-scrollbar flex flex-nowrap gap-2 overflow-x-auto py-0.5 ${
                ports.length > 3 ? 'kw-scroll-mask-x pr-6' : ''
              }`}
            >
              {ports.map((p) => (
                <button
                  key={`${p.host}:${p.port}`}
                  type="button"
                  onClick={() =>
                    onOpenEditor({
                      name: p.suggested_name || p.process || `服务 ${p.port}`,
                      host: p.host && p.host !== '0.0.0.0' && p.host !== '::' ? p.host : '127.0.0.1',
                      port: p.port,
                      websocket: true,
                      access_mode: 'private'
                    })
                  }
                  className="kw-btn-sec h-9 shrink-0 rounded-full px-3.5 kw-text-meta"
                >
                  <span className="h-1.5 w-1.5 rounded-full bg-emerald-600" />
                  <span className="font-mono font-semibold">:{p.port}</span>
                  {(p.suggested_name || p.process) && (
                    <span className="text-[var(--color-text-secondary)]">
                      {(p.suggested_name || p.process || '')
                        .replace(/\uFFFD/g, '')
                        .replace(/\s*\(\d+\)\s*$/, '')
                        .trim()}
                    </span>
                  )}
                </button>
              ))}
            </div>
          </div>
        )}

        <button
          type="button"
          onClick={() => onOpenEditor({ host: '127.0.0.1', websocket: true, access_mode: 'private' })}
          className="kw-btn-primary mt-5 h-10 rounded-full px-5 text-sm"
        >
          <Plus className="h-4 w-4" strokeWidth={2.2} />
          <span>添加第一个应用</span>
        </button>
      </div>
    </div>
  );
}

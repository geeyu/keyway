import { useMemo, useState } from 'react';
import {
  ChevronRight,
  LayoutGrid,
  List,
  Plus,
  RefreshCw,
  Share2,
  SlidersHorizontal
} from 'lucide-react';
import { ServiceAvatar } from '../components/service/ServiceAvatar';
import { AccessModeBadge, HealthStatusBadge } from '../components/service/ServiceBadges';
import { ServiceCard } from '../components/service/ServiceCard';
import { EmptyHero, FirstRunOnboardingCard } from '../components/service/ServiceOnboarding';
import { ServiceRouteTable } from '../components/service/ServiceRouteTable';
import {
  InsetGroup,
  SpringSegmented,
  SwipeActionRow,
  type SwipeAction
} from '../components/ui/NativePrimitives';
import { boot, publicOrigin, serviceAccessMode, serviceProxyURL } from '../lib/api';
import { triggerHaptic } from '../lib/haptics';
import { accessModeMeta } from '../lib/icons';
import {
  useGatewayData,
  useNavigation,
  useOverlayActions,
  useSearch,
  useTelemetry
} from '../lib/store';
import type { Service } from '../lib/types';

type ViewMode = 'grid' | 'table';

const ONBOARDING_STORAGE_KEY = 'keyway:onboarding-v1';

/**
 * Keyway v4.0 Precision Gateway Command Deck:
 * - Above-the-fold Hero Lifeline Header + sole high-contrast Cobalt CTA ("添加应用")
 * - Dual-View Desktop Mode: Compact Unified Grid + Precision Route Table
 * - Semantic buttons, >=28px desktop / >=44px mobile interactive targets.
 */
export function AppsView() {
  const { services, settings } = useGatewayData();
  const { health, probing, probeHealth } = useTelemetry();
  const { openApp } = useNavigation();
  const { searchQuery, setSearchQuery } = useSearch();
  const { openEditor, openShare, setActionSvc, setInstallOpen } = useOverlayActions();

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
  const useUnifiedGrid = !category && flatList.length <= 12;

  return (
    <div className="mx-auto w-full max-w-[var(--size-container-max)] px-4 pt-3 pb-2 lg:px-0 lg:pt-0 lg:pb-0">
      {/* Desktop Hero Command Deck */}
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

      {/* Filter & Dual-View Toolbar */}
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
          {/* Mobile (< lg): Native Inset Grouped List */}
          <div className="lg:hidden">
            {grouped.map((group) => (
              <InsetGroup
                key={group.name}
                header={categories.length > 1 ? group.name : undefined}
                headerRight={categories.length > 1 ? `${group.items.length} 项` : undefined}
              >
                {group.items.map((svc) => {
                  const h = health[svc.id];
                  const mode = serviceAccessMode(svc);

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
                            <HealthStatusBadge health={h} compact />
                          </div>
                          <div className="mt-1 flex items-center gap-1.5">
                            <AccessModeBadge mode={mode} size="xs" />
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

          {/* Desktop (>= lg): Unified Grid OR Precision Route Table */}
          <div className="hidden lg:block">
            {viewMode === 'table' ? (
              <ServiceRouteTable
                services={flatList}
                health={health}
                settings={settings}
                onOpen={openApp}
                onShare={openShare}
                onMore={setActionSvc}
              />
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

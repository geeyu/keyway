import { useCallback, useEffect, useMemo, useState } from 'react';
import {
  Clock,
  Copy,
  ExternalLink,
  Folder,
  Globe,
  Link2,
  Lock,
  MoreHorizontal,
  Plus,
  QrCode,
  RefreshCw,
  RotateCcw,
  Share2,
  Sparkles,
  Trash2,
  Wifi,
  X
} from 'lucide-react';
import { toast } from 'sonner';
import { GlassSheet } from '../components/GlassSheet';
import { GlassIconTile, ServiceAvatar } from '../components/ServiceAvatar';
import {
  InsetGroup,
  SpringSegmented,
  SwipeActionRow,
  type SwipeAction
} from '../components/native/NativePrimitives';
import { api, copyText, fmtTime, lanOrigin, publicOrigin } from '../lib/api';
import { triggerHaptic } from '../lib/haptics';
import { useKeyway } from '../lib/store';
import type { Service, ShareCapability, ShareLink } from '../lib/types';

type FilterMode = 'all' | 'service' | 'upstream' | 'static' | 'lan' | 'passcode' | 'permanent';

const CAP_LABELS: Record<ShareCapability, string> = {
  readonly: '只读',
  interactive: '可写',
  realtime: '实时 WS'
};

function formatSharePath(p?: string): string {
  if (!p) return '';
  try {
    return decodeURIComponent(p);
  } catch {
    return p;
  }
}

function isShareExhausted(sh: ShareLink): boolean {
  return sh.max_uses > 0 && sh.used_count >= sh.max_uses;
}

function formatExpiryShort(iso?: string): string {
  if (!iso) return '永久有效';
  const target = new Date(iso).getTime();
  if (Number.isNaN(target)) return fmtTime(iso);
  const diffMs = target - Date.now();
  if (diffMs <= 0) return '已过期';
  const diffMin = Math.floor(diffMs / 60000);
  if (diffMin < 60) return `剩余 ${Math.max(1, diffMin)} 分钟`;
  const diffHours = Math.floor(diffMin / 60);
  if (diffHours < 48) return `剩余 ${diffHours} 小时`;
  const diffDays = Math.floor(diffHours / 24);
  if (diffDays <= 60) return `剩余 ${diffDays} 天`;
  return `截止 ${fmtTime(iso).slice(0, 16)}`;
}

function formatUsage(sh: ShareLink): string {
  return sh.max_uses > 0 ? `${sh.used_count} / ${sh.max_uses}` : `${sh.used_count} / 不限`;
}

/**
 * Keyway v2 First-Class Shares Center (#shares):
 * Unified command deck for all decoupled /s/<key>/ proxy & static shares.
 */
export function SharesView() {
  const {
    services,
    settings,
    searchQuery,
    setSearchQuery,
    sharesRevision,
    setActiveSharesCount,
    sharesServiceFilter,
    setSharesServiceFilter,
    openNewShare,
    confirm
  } = useKeyway();

  const [items, setItems] = useState<ShareLink[]>([]);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [cleaning, setCleaning] = useState(false);
  const [error, setError] = useState('');
  const [filterMode, setFilterMode] = useState<FilterMode>('all');
  const [inspectShare, setInspectShare] = useState<ShareLink | null>(null);

  const load = useCallback(
    async (silent = false) => {
      if (silent) setRefreshing(true);
      else setLoading(true);
      setError('');
      try {
        const data = await api<{ shares?: ShareLink[] }>('/_/api/shares');
        const list = Array.isArray(data.shares) ? data.shares : [];
        setItems(list);
        setActiveSharesCount(list.filter((s) => !isShareExhausted(s)).length);
      } catch (err: any) {
        setError(err?.message || '加载分享列表失败');
      } finally {
        setLoading(false);
        setRefreshing(false);
      }
    },
    [setActiveSharesCount]
  );

  useEffect(() => {
    void load(items.length > 0);
  }, [sharesRevision]);

  const svcMap = useMemo(() => new Map<string, Service>(services.map((s) => [s.id, s])), [services]);
  const activeFilterSvc = sharesServiceFilter ? svcMap.get(sharesServiceFilter) || null : null;

  const summary = useMemo(() => {
    let active = 0;
    let service = 0;
    let upstream = 0;
    let staticCnt = 0;
    let lan = 0;
    let passcode = 0;
    let permanent = 0;
    for (const sh of items) {
      if (!isShareExhausted(sh)) active++;
      if (sh.target_type === 'service') service++;
      else if (sh.target_type === 'upstream') upstream++;
      else if (sh.target_type === 'static') staticCnt++;
      if (sh.network === 'lan') lan++;
      if (sh.has_passcode) passcode++;
      if (!sh.expires_at) permanent++;
    }
    return { total: items.length, active, service, upstream, staticCnt, lan, passcode, permanent };
  }, [items]);

  const filterOptions = useMemo(() => {
    const opts: Array<{ value: FilterMode; label: string }> = [
      { value: 'all', label: `全部 ${summary.total}` }
    ];
    if (summary.service > 0 || filterMode === 'service') opts.push({ value: 'service', label: `应用 ${summary.service}` });
    if (summary.upstream > 0 || filterMode === 'upstream') opts.push({ value: 'upstream', label: `直连代理 ${summary.upstream}` });
    if (summary.staticCnt > 0 || filterMode === 'static') opts.push({ value: 'static', label: `本地静态 ${summary.staticCnt}` });
    if (summary.lan > 0 || filterMode === 'lan') opts.push({ value: 'lan', label: `仅限内网 ${summary.lan}` });
    if (summary.passcode > 0 || filterMode === 'passcode') opts.push({ value: 'passcode', label: `口令 ${summary.passcode}` });
    if (summary.permanent > 0 || filterMode === 'permanent') opts.push({ value: 'permanent', label: `永久 ${summary.permanent}` });
    return opts;
  }, [summary, filterMode]);

  const visibleItems = useMemo(() => {
    const q = searchQuery.trim().toLowerCase();
    return items.filter((sh) => {
      if (sharesServiceFilter && (sh.target_type !== 'service' || sh.service_id !== sharesServiceFilter)) {
        return false;
      }
      if (filterMode === 'service' && sh.target_type !== 'service') return false;
      if (filterMode === 'upstream' && sh.target_type !== 'upstream') return false;
      if (filterMode === 'static' && sh.target_type !== 'static') return false;
      if (filterMode === 'lan' && sh.network !== 'lan') return false;
      if (filterMode === 'passcode' && !sh.has_passcode) return false;
      if (filterMode === 'permanent' && Boolean(sh.expires_at)) return false;
      if (!q) return true;
      const svc = sh.service_id ? svcMap.get(sh.service_id) : undefined;
      return [
        sh.name,
        sh.slug ? `/s/${sh.slug}/` : '',
        sh.target_url,
        sh.target_path,
        svc?.name,
        sh.network === 'lan' ? '内网 仅限内网 lan' : '公网 public',
        sh.has_passcode ? '口令 passcode' : '',
        CAP_LABELS[sh.capability] || ''
      ]
        .join(' ')
        .toLowerCase()
        .includes(q);
    });
  }, [items, sharesServiceFilter, filterMode, searchQuery, svcMap]);

  const buildShareURLs = useCallback(
    (sh: ShareLink) => {
      if (!sh.slug) return { primary: '', lan: '' };
      const pub = publicOrigin(settings).replace(/\/+$/, '');
      const lan = lanOrigin(settings).replace(/\/+$/, '');
      const suffix = `/s/${sh.slug}/`;
      const lanURL = lan ? `${lan}${suffix}` : '';
      if (sh.network === 'lan') {
        return { primary: lanURL || `${window.location.origin.replace(/\/+$/, '')}${suffix}`, lan: lanURL };
      }
      return { primary: `${pub}${suffix}`, lan: lanURL && lanURL !== `${pub}${suffix}` ? lanURL : '' };
    },
    [settings]
  );

  const resolveShareMeta = useCallback(
    (sh: ShareLink) => {
      const svc = sh.service_id ? svcMap.get(sh.service_id) : undefined;
      const targetDesc =
        sh.target_type === 'service'
          ? `${svc?.name || sh.service_id}${sh.target_path ? ` · ${formatSharePath(sh.target_path)}` : ''}`
          : sh.target_url || '';
      const title = sh.name || (sh.slug ? `/s/${sh.slug}/` : targetDesc || sh.id);
      return { svc, targetDesc, title };
    },
    [svcMap]
  );

  const handleClean = async () => {
    setCleaning(true);
    triggerHaptic('light');
    try {
      const res = await api<{ pruned?: number }>('/_/api/shares/clean', { method: 'POST' });
      const n = Number(res.pruned) || 0;
      if (n > 0) {
        toast.success(`已清理 ${n} 条过期或耗尽的分享记录`);
        await load(true);
      } else {
        toast.success('当前没有过期或耗尽的分享记录');
      }
    } catch (err: any) {
      toast.error(err?.message || '清理失败');
    } finally {
      setCleaning(false);
    }
  };

  const handleRevoke = async (sh: ShareLink, label: string) => {
    const ok = await confirm({
      title: `吊销「${label}」分享`,
      message: '吊销后对应的 /s/<key>/ 链接及全部已解锁访客会立即失效。',
      confirmLabel: '吊销分享',
      danger: true
    });
    if (!ok) return;
    try {
      await api(`/_/api/shares/${encodeURIComponent(sh.id)}`, { method: 'DELETE' });
      if (inspectShare?.id === sh.id) setInspectShare(null);
      toast.success('已吊销该分享链接');
      await load(true);
    } catch (err: any) {
      toast.error(err?.message || '吊销失败');
    }
  };

  const handleRemint = (sh: ShareLink) => {
    triggerHaptic('selection');
    setInspectShare(null);
    const svc = sh.service_id ? svcMap.get(sh.service_id) : undefined;
    openNewShare({
      targetType: sh.target_type,
      service: svc || null,
      context: sh.target_path ? { targetPath: sh.target_path, pageTitle: sh.name || undefined } : null,
      targetURL: sh.target_url || '',
      name: sh.name || '',
      network: sh.network,
      capability: sh.capability
    });
  };

  const hasFilter = Boolean(searchQuery.trim() || filterMode !== 'all' || sharesServiceFilter);
  const inspectedMeta = inspectShare ? resolveShareMeta(inspectShare) : null;
  const inspectedURLs = inspectShare ? buildShareURLs(inspectShare) : null;

  return (
    <div className="mx-auto w-full max-w-[var(--size-container-max)] space-y-5">
      {/* Desktop Hero Command Deck (Calm, focused, zero duplicate counts) */}
      <section className="kw-surface hidden items-center justify-between gap-4 rounded-[var(--radius-lg)] px-5 py-4 lg:flex">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2.5">
            <h1 className="text-xl font-semibold tracking-tight text-[var(--color-text-primary)]">
              分享
            </h1>
            <span className="inline-flex items-center gap-1.5 rounded-full border border-[var(--color-border-subtle)] bg-[var(--color-accent-primary-soft)] px-2.5 py-0.5 font-mono text-xs font-semibold text-[var(--color-accent-primary)] tabular">
              <span>{summary.active} 条生效中</span>
            </span>
          </div>
          <p className="mt-1 truncate kw-text-meta text-[var(--color-text-secondary)]">
            通过 <span className="font-mono">/s/&lt;key&gt;/</span> 独立代理直出任意内网链接、本地静态目录或应用子路径，完全隔离内部路由。
          </p>
        </div>

        <div className="flex shrink-0 items-center gap-2">
          <button
            type="button"
            disabled={cleaning}
            onClick={() => void handleClean()}
            className="kw-btn-sec h-9 rounded-full px-3.5 text-sm"
          >
            <Sparkles className="h-3.5 w-3.5" />
            <span>{cleaning ? '清理中…' : '清理失效'}</span>
          </button>
          <button
            type="button"
            disabled={refreshing}
            onClick={() => void load(true)}
            aria-label="刷新分享列表"
            title="刷新分享列表"
            className="kw-btn-sec h-9 w-9 rounded-full"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${refreshing ? 'animate-spin' : ''}`} />
          </button>
          <button
            type="button"
            onClick={() => {
              triggerHaptic('selection');
              openNewShare(activeFilterSvc ? { targetType: 'service', service: activeFilterSvc } : null);
            }}
            className="kw-btn-primary h-9 rounded-full px-4 text-sm"
          >
            <Plus className="h-4 w-4" strokeWidth={2.2} />
            <span>新建分享</span>
          </button>
        </div>
      </section>

      {/* Mobile Compact Action Strip (44px+ touch target) */}
      <div className="flex items-center justify-between gap-2 lg:hidden">
        <div className="flex min-w-0 flex-wrap items-center gap-1.5 text-xs text-[var(--color-text-secondary)] tabular">
          <span>口令 {summary.passcode}</span>
          <span className="text-[var(--color-border-strong)]">/</span>
          <span>仅限内网 {summary.lan}</span>
          <span className="text-[var(--color-border-strong)]">/</span>
          <span>永久 {summary.permanent}</span>
        </div>
        <button
          type="button"
          disabled={cleaning}
          onClick={() => void handleClean()}
          className="kw-btn-sec h-11 shrink-0 rounded-full px-3.5 text-xs"
        >
          <Sparkles className="h-3.5 w-3.5" />
          <span>清理失效</span>
        </button>
      </div>

      {/* Filter Toolbar */}
      {items.length > 0 && (
        <div className="flex flex-wrap items-center justify-between gap-3">
          {/* Mobile (< lg): Open horizontal pill strip with alpha right-fade affordance (never hard-clips characters inside oval border) */}
          <div
            role="tablist"
            aria-label="按类型或权限筛选分享"
            className="kw-scroll-mask-x no-scrollbar flex w-full flex-nowrap items-center gap-1.5 overflow-x-auto py-0.5 pr-10 lg:hidden"
          >
            {filterOptions.map((opt) => {
              const active = filterMode === opt.value;
              return (
                <button
                  key={opt.value}
                  type="button"
                  role="tab"
                  aria-selected={active}
                  onClick={() => {
                    triggerHaptic('selection');
                    setFilterMode(opt.value);
                  }}
                  className={`inline-flex min-h-11 shrink-0 cursor-pointer items-center rounded-full border px-3.5 text-xs font-medium whitespace-nowrap transition-colors tabular ${
                    active
                      ? 'kw-nav-item-active font-semibold text-[var(--color-text-primary)]'
                      : 'border-[var(--color-border-subtle)] bg-[var(--color-bg-surface)] text-[var(--color-text-secondary)]'
                  }`}
                >
                  {opt.label}
                </button>
              );
            })}
          </div>

          {/* Desktop (>= lg): Signature Liquid Glass SpringSegmented Rail */}
          <div className="hidden lg:block">
            <SpringSegmented<FilterMode>
              options={filterOptions}
              value={filterMode}
              onChange={setFilterMode}
              layoutId="kw-shares-filter"
              ariaLabel="按类型或权限筛选分享"
            />
          </div>

          {sharesServiceFilter && (
            <div className="inline-flex items-center gap-1.5 rounded-full border border-[var(--color-border-subtle)] bg-[var(--color-accent-primary-soft)] px-3 py-1 text-xs font-medium text-[var(--color-accent-primary)]">
              <span>仅看应用：{activeFilterSvc?.name || sharesServiceFilter}</span>
              <button
                type="button"
                onClick={() => setSharesServiceFilter('')}
                aria-label="清除应用筛选"
                className="inline-flex h-5 w-5 items-center justify-center rounded-full hover:bg-[var(--color-bg-surface)]"
              >
                <X className="h-3 w-3" />
              </button>
            </div>
          )}
        </div>
      )}

      {/* Error State (Recoverable) */}
      {error && (
        <div
          role="alert"
          className="kw-surface flex flex-wrap items-center justify-between gap-3 rounded-[var(--radius-lg)] border border-red-600/25 bg-[var(--color-accent-danger-soft)] px-4 py-3.5 text-sm text-[var(--color-accent-danger)]"
        >
          <span>{error}</span>
          <button
            type="button"
            onClick={() => void load(false)}
            className="kw-btn-sec h-9 rounded-full px-3.5 text-xs"
          >
            重试
          </button>
        </div>
      )}

      {/* Main Content States */}
      {loading ? (
        <div
          aria-label="正在加载分享列表"
          className="kw-surface divide-y divide-[var(--color-border-subtle)] overflow-hidden rounded-[var(--radius-lg)]"
        >
          {[0, 1, 2, 3].map((n) => (
            <div key={n} className="flex items-center justify-between gap-4 px-5 py-4">
              <div className="flex min-w-0 flex-1 items-center gap-3">
                <div className="h-9 w-9 shrink-0 rounded-[var(--radius-sm)] bg-[var(--color-bg-subtle)]" />
                <div className="min-w-0 flex-1 space-y-2">
                  <div className="h-4 w-44 rounded bg-[var(--color-bg-subtle)]" />
                  <div className="h-3 w-72 max-w-full rounded bg-[var(--color-bg-subtle)]" />
                </div>
              </div>
              <div className="h-8 w-24 shrink-0 rounded-full bg-[var(--color-bg-subtle)]" />
            </div>
          ))}
        </div>
      ) : items.length === 0 && !error ? (
        <section className="kw-surface rounded-[var(--radius-lg)] p-6">
          <div className="max-w-2xl">
            <h2 className="text-base font-semibold tracking-tight text-[var(--color-text-primary)]">
              还没有生效中的对外分享
            </h2>
            <p className="mt-1.5 text-sm leading-relaxed text-[var(--color-text-secondary)]">
              所有分享均通过独立的 <span className="font-mono">/s/&lt;key&gt;/</span> 代理直出，支持任意内网地址转公网、托管本地静态页面，以及口令、仅限内网、永久或自定义时长控制。
            </p>
            <div className="mt-5 flex flex-wrap items-center gap-2.5">
              <button
                type="button"
                onClick={() => openNewShare({ targetType: 'upstream' })}
                className="kw-btn-primary h-10 rounded-full px-4 text-sm"
              >
                <Link2 className="h-4 w-4" />
                <span>代理任意内网链接</span>
              </button>
              <button
                type="button"
                onClick={() => openNewShare({ targetType: 'static' })}
                className="kw-btn-sec h-10 rounded-full px-4 text-sm"
              >
                <Folder className="h-4 w-4" />
                <span>托管本地文件 / 目录</span>
              </button>
              {services.length > 0 && (
                <button
                  type="button"
                  onClick={() => openNewShare({ targetType: 'service', service: services[0] })}
                  className="kw-btn-sec h-10 rounded-full px-4 text-sm"
                >
                  <Share2 className="h-4 w-4" />
                  <span>分享已挂载应用</span>
                </button>
              )}
            </div>
          </div>
        </section>
      ) : visibleItems.length === 0 ? (
        <div className="kw-surface rounded-[var(--radius-lg)] px-6 py-12 text-center">
          <div className="text-base font-semibold text-[var(--color-text-primary)]">
            {searchQuery.trim() ? `没有匹配「${searchQuery.trim()}」的分享` : '当前筛选条件下暂无分享'}
          </div>
          <p className="mt-1.5 kw-text-meta text-[var(--color-text-secondary)]">
            可清除筛选条件查看全部 {items.length} 条分享链接。
          </p>
          {hasFilter && (
            <button
              type="button"
              onClick={() => {
                triggerHaptic('selection');
                setSearchQuery('');
                setFilterMode('all');
                setSharesServiceFilter('');
              }}
              className="kw-btn-primary mt-4 h-10 rounded-full px-4 text-sm"
            >
              清除筛选
            </button>
          )}
        </div>
      ) : (
        <>
          {/* Mobile (< lg): Native Inset Grouped List with 2-line readable paths + explicit action button */}
          <div className="lg:hidden">
            <InsetGroup header="生效列表" headerRight={`${visibleItems.length} 条`}>
              {visibleItems.map((sh) => {
                const { svc, targetDesc, title } = resolveShareMeta(sh);
                const exhausted = isShareExhausted(sh);
                const urls = buildShareURLs(sh);

                const swipeActions: SwipeAction[] = [
                  ...(urls.primary
                    ? [
                        {
                          key: 'copy',
                          label: '复制',
                          tone: 'primary' as const,
                          icon: <Copy className="h-4 w-4" />,
                          onAction: () => void copyText(urls.primary, '已复制分享链接')
                        }
                      ]
                    : [
                        {
                          key: 'remint',
                          label: '重发',
                          tone: 'primary' as const,
                          icon: <RotateCcw className="h-4 w-4" />,
                          onAction: () => handleRemint(sh)
                        }
                      ]),
                  {
                    key: 'revoke',
                    label: '吊销',
                    tone: 'danger' as const,
                    icon: <Trash2 className="h-4 w-4" />,
                    onAction: () => void handleRevoke(sh, title)
                  }
                ];

                return (
                  <SwipeActionRow
                    key={sh.id}
                    actions={swipeActions}
                    onPress={() => {
                      triggerHaptic('selection');
                      setInspectShare(sh);
                    }}
                  >
                    <div className="flex w-full items-start gap-3 py-3 pr-2 pl-4 text-left">
                      <ShareLeadIcon share={sh} service={svc} />
                      <div className="min-w-0 flex-1">
                        <div className="flex items-center justify-between gap-2">
                          <span className="truncate text-sm font-semibold text-[var(--color-text-primary)]">
                            {title}
                          </span>
                          <span
                            className={`shrink-0 rounded-full px-2 py-0.5 text-xs font-medium ${
                              exhausted
                                ? 'bg-[var(--color-accent-danger-soft)] text-[var(--color-accent-danger)]'
                                : sh.network === 'lan'
                                  ? 'bg-[var(--color-accent-ok-soft)] text-[var(--color-accent-ok)]'
                                  : 'bg-[var(--color-accent-primary-soft)] text-[var(--color-accent-primary)]'
                            }`}
                          >
                            {exhausted ? '已耗尽' : sh.network === 'lan' ? '仅限内网' : '公网'}
                          </span>
                        </div>

                        <div className="mt-1 font-mono text-xs font-medium text-[var(--color-accent-primary)]">
                          {sh.slug ? `/s/${sh.slug}/` : '随机密链（仅创建时完整展示）'}
                        </div>

                        {targetDesc && (
                          <div className="mt-0.5 line-clamp-2 break-all font-mono text-xs text-[var(--color-text-secondary)]">
                            → {targetDesc}
                          </div>
                        )}

                        <div className="mt-1.5 flex flex-wrap items-center gap-x-2 gap-y-1 font-mono text-xs text-[var(--color-text-muted)] tabular">
                          {sh.has_passcode && (
                            <span className="inline-flex items-center gap-0.5 rounded-full bg-[var(--color-accent-warn-soft)] px-2 py-0.5 font-sans text-xs font-medium text-[var(--color-accent-warn)]">
                              <Lock className="h-3 w-3" />
                              口令
                            </span>
                          )}
                          <span>{CAP_LABELS[sh.capability] || '只读'}</span>
                          <span>访问 {formatUsage(sh)}</span>
                          <span>{formatExpiryShort(sh.expires_at)}</span>
                        </div>
                      </div>

                      <span
                        aria-hidden="true"
                        className="flex h-11 w-9 shrink-0 items-center justify-center text-[var(--color-text-muted)]"
                      >
                        <MoreHorizontal className="h-4.5 w-4.5" />
                      </span>
                    </div>
                  </SwipeActionRow>
                );
              })}
            </InsetGroup>
            <p className="px-1 text-center text-xs text-[var(--color-text-muted)]">
              点开任意分享查看完整路径与二维码，左滑快捷复制或吊销
            </p>
          </div>

          {/* Desktop (>= lg): Precision Scannable Share Rows (Fixed column anchors + Jewel Glass icons) */}
          <div className="kw-surface hidden overflow-hidden rounded-[var(--radius-lg)] lg:block">
            <div className="divide-y divide-[var(--color-border-subtle)]">
              {visibleItems.map((sh) => {
                const { svc, targetDesc, title } = resolveShareMeta(sh);
                const exhausted = isShareExhausted(sh);
                const urls = buildShareURLs(sh);

                return (
                  <div
                    key={sh.id}
                    className="flex items-center justify-between gap-4 px-5 py-4 transition-colors hover:bg-[var(--color-bg-canvas)]/70"
                  >
                    <div className="flex min-w-0 flex-1 items-start gap-3.5">
                      <ShareLeadIcon share={sh} service={svc} />
                      <div className="min-w-0 flex-1">
                        <div className="flex flex-wrap items-center gap-1.5">
                          <span className="truncate text-sm font-semibold text-[var(--color-text-primary)]">
                            {title}
                          </span>
                          <span
                            className={`inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-xs font-medium ${
                              sh.network === 'lan'
                                ? 'bg-[var(--color-accent-ok-soft)] text-[var(--color-accent-ok)]'
                                : 'bg-[var(--color-accent-primary-soft)] text-[var(--color-accent-primary)]'
                            }`}
                          >
                            {sh.network === 'lan' ? <Wifi className="h-3 w-3" /> : <Globe className="h-3 w-3" />}
                            <span>{sh.network === 'lan' ? '仅限内网' : '公网'}</span>
                          </span>
                          {sh.has_passcode && (
                            <span className="inline-flex items-center gap-1 rounded-full bg-[var(--color-accent-warn-soft)] px-2 py-0.5 text-xs font-medium text-[var(--color-accent-warn)]">
                              <Lock className="h-3 w-3" />
                              <span>口令</span>
                            </span>
                          )}
                          <span className="rounded-full bg-[var(--color-bg-subtle)] px-2 py-0.5 text-xs font-medium text-[var(--color-text-secondary)]">
                            {sh.target_type === 'static'
                              ? '本地静态'
                              : sh.target_type === 'upstream'
                                ? '直连代理'
                                : '应用服务'} · {CAP_LABELS[sh.capability] || '只读'}
                          </span>
                          {exhausted && (
                            <span className="rounded-full bg-[var(--color-accent-danger-soft)] px-2 py-0.5 text-xs font-semibold text-[var(--color-accent-danger)]">
                              次数已用尽
                            </span>
                          )}
                        </div>

                        <div className="mt-1 flex flex-wrap items-center gap-x-2 gap-y-0.5 font-mono text-xs">
                          {sh.slug ? (
                            <span className="font-semibold text-[var(--color-accent-primary)]">
                              /s/{sh.slug}/
                            </span>
                          ) : (
                            <span className="text-[var(--color-text-muted)]">
                              随机密链（仅创建时完整展示一次）
                            </span>
                          )}
                          {targetDesc && (
                            <>
                              <span className="text-[var(--color-border-strong)]">→</span>
                              <span className="truncate text-[var(--color-text-secondary)]" title={targetDesc}>
                                {targetDesc}
                              </span>
                            </>
                          )}
                        </div>
                      </div>
                    </div>

                    {/* Right Fixed-Width Telemetry + Separated Action Column */}
                    <div className="flex shrink-0 items-center gap-4">
                      <div className="hidden w-28 text-right xl:block">
                        <div className="font-mono text-xs font-medium text-[var(--color-text-primary)] tabular">
                          访问 {formatUsage(sh)}
                        </div>
                        <div className="mt-0.5 inline-flex items-center justify-end gap-1 font-mono text-xs text-[var(--color-text-muted)] tabular">
                          <Clock className="h-3 w-3 shrink-0" />
                          <span>{formatExpiryShort(sh.expires_at)}</span>
                        </div>
                      </div>

                      <div className="flex w-48 items-center justify-end gap-1">
                        {urls.primary ? (
                          <>
                            <button
                              type="button"
                              onClick={() => void copyText(urls.primary, '已复制分享链接')}
                              className="kw-btn-sec h-8 rounded-full px-3 text-xs"
                            >
                              <Copy className="h-3.5 w-3.5" />
                              <span>复制</span>
                            </button>
                            <button
                              type="button"
                              onClick={() => setInspectShare(sh)}
                              aria-label={`查看 ${title} 详情与二维码`}
                              title="详情与二维码"
                              className="kw-btn-ghost h-8 w-8 rounded-full"
                            >
                              <QrCode className="h-3.5 w-3.5" />
                            </button>
                            <a
                              href={urls.primary}
                              target="_blank"
                              rel="noopener noreferrer"
                              aria-label={`新标签页打开 ${title}`}
                              title="新标签页预览"
                              className="kw-btn-ghost h-8 w-8 rounded-full"
                            >
                              <ExternalLink className="h-3.5 w-3.5" />
                            </a>
                          </>
                        ) : (
                          <button
                            type="button"
                            onClick={() => handleRemint(sh)}
                            className="kw-btn-sec h-8 rounded-full px-3 text-xs"
                            title="按相同目标重新生成一个新链接"
                          >
                            <RotateCcw className="h-3.5 w-3.5" />
                            <span>重新生成</span>
                          </button>
                        )}
                        <span
                          className="ml-1 border-l border-[var(--color-border-subtle)] pl-1.5"
                          aria-hidden="false"
                        >
                          <button
                            type="button"
                            onClick={() => void handleRevoke(sh, title)}
                            aria-label={`吊销 ${title} 分享`}
                            title="吊销分享"
                            className="flex h-8 w-8 cursor-pointer items-center justify-center rounded-full text-[var(--color-accent-danger)] transition-colors hover:bg-[var(--color-accent-danger-soft)]"
                          >
                            <Trash2 className="h-3.5 w-3.5" />
                          </button>
                        </span>
                      </div>
                    </div>
                  </div>
                );
              })}
            </div>
          </div>
        </>
      )}

      {/* Unified Share Detail, Full Target Path, QR Code & Actions Sheet */}
      <GlassSheet
        open={Boolean(inspectShare)}
        onOpenChange={(v) => {
          if (!v) setInspectShare(null);
        }}
        lead={inspectShare ? <ShareLeadIcon share={inspectShare} service={inspectedMeta?.svc} /> : undefined}
        title={inspectedMeta?.title || '分享详情'}
        subtitle={
          inspectShare?.network === 'lan'
            ? '仅限内网 / 组网环境访问（公网请求将返回 403）'
            : '公网与内网均可通过独立代理链接访问'
        }
        maxWidthClass="max-w-[var(--kw-modal-w-sm)]"
        footer={
          inspectShare && inspectedMeta && inspectedURLs && (
            <div className="flex items-center gap-2">
              {inspectedURLs.primary ? (
                <>
                  <button
                    type="button"
                    onClick={() => void copyText(inspectedURLs.primary, '已复制分享链接')}
                    className="kw-btn-primary h-11 flex-1 rounded-full text-sm"
                  >
                    <Copy className="h-4 w-4" />
                    <span>复制链接</span>
                  </button>
                  <a
                    href={inspectedURLs.primary}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="kw-btn-sec h-11 rounded-full px-4 text-sm"
                  >
                    <ExternalLink className="h-4 w-4" />
                    <span>打开</span>
                  </a>
                </>
              ) : (
                <button
                  type="button"
                  onClick={() => handleRemint(inspectShare)}
                  className="kw-btn-primary h-11 flex-1 rounded-full text-sm"
                >
                  <RotateCcw className="h-4 w-4" />
                  <span>按同目标重新生成</span>
                </button>
              )}
              <button
                type="button"
                onClick={() => void handleRevoke(inspectShare, inspectedMeta.title)}
                aria-label="吊销该分享"
                title="吊销该分享"
                className="kw-btn-danger h-11 w-11 shrink-0 rounded-full"
              >
                <Trash2 className="h-4 w-4" />
              </button>
            </div>
          )
        }
      >
        {inspectShare && inspectedMeta && inspectedURLs && (
          <div className="space-y-4">
            {inspectedURLs.primary && (
              <div className="flex flex-col items-center gap-2 rounded-[var(--radius-md)] bg-[var(--color-bg-subtle)] p-4">
                <img
                  src={`/_/api/system/qr?url=${encodeURIComponent(inspectedURLs.primary)}`}
                  alt={`分享链接二维码：${inspectedMeta.title}`}
                  width={176}
                  height={176}
                  className="h-44 w-44 rounded-[var(--radius-sm)] bg-white p-2 shadow-[var(--shadow-sm)]"
                />
                <span className="text-xs text-[var(--color-text-secondary)]">
                  {inspectShare.network === 'lan'
                    ? '二维码对应下方内网链接（需同局域网扫码）'
                    : '二维码对应下方对外入口链接，手机扫码直达'}
                </span>
              </div>
            )}

            <div className="divide-y divide-[var(--color-border-subtle)] overflow-hidden rounded-[var(--radius-md)] border border-[var(--color-border-subtle)] bg-[var(--color-bg-surface)] text-xs">
              <div className="space-y-1 px-3.5 py-2.5">
                <div className="text-[var(--color-text-muted)]">对外入口</div>
                <div className="break-all font-mono font-medium text-[var(--color-text-primary)]">
                  {inspectedURLs.primary || '随机密链（基于安全原则仅创建时展示一次，忘记可点击下方重新生成）'}
                </div>
              </div>
              {inspectedURLs.lan && inspectedURLs.lan !== inspectedURLs.primary && (
                <div className="flex items-center justify-between gap-2 px-3.5 py-2.5">
                  <div className="min-w-0">
                    <div className="text-[var(--color-text-muted)]">内网直连入口</div>
                    <div className="mt-0.5 break-all font-mono text-[var(--color-text-secondary)]">
                      {inspectedURLs.lan}
                    </div>
                  </div>
                  <button
                    type="button"
                    onClick={() => void copyText(inspectedURLs.lan, '已复制内网分享链接')}
                    className="kw-btn-sec h-8 shrink-0 rounded-full px-2.5 text-xs"
                  >
                    复制
                  </button>
                </div>
              )}
              <div className="space-y-1 px-3.5 py-2.5">
                <div className="text-[var(--color-text-muted)]">完整代理目标</div>
                <div className="break-all font-mono text-[var(--color-text-primary)]">
                  {inspectedMeta.targetDesc || '—'}
                </div>
              </div>
              <div className="flex items-center justify-between gap-3 px-3.5 py-2.5">
                <span className="text-[var(--color-text-muted)]">策略与权限</span>
                <span className="font-medium text-[var(--color-text-primary)]">
                  {inspectShare.network === 'lan' ? '仅限内网' : '公网'} ·{' '}
                  {inspectShare.has_passcode ? '口令保护' : inspectShare.slug ? '直达短链' : '随机密链'} ·{' '}
                  {CAP_LABELS[inspectShare.capability] || '只读'}
                </span>
              </div>
              <div className="flex items-center justify-between gap-3 px-3.5 py-2.5 tabular">
                <span className="text-[var(--color-text-muted)]">访问计数 / 有效期</span>
                <span className="font-mono text-[var(--color-text-primary)]">
                  {formatUsage(inspectShare)} · {formatExpiryShort(inspectShare.expires_at)}
                </span>
              </div>
            </div>
          </div>
        )}
      </GlassSheet>
    </div>
  );
}

function ShareLeadIcon({ share, service }: { share: ShareLink; service?: Service }) {
  if (share.target_type === 'service' && service) {
    return (
      <div className="mt-0.5 shrink-0">
        <ServiceAvatar svc={service} size="sm" />
      </div>
    );
  }
  if (share.target_type === 'static') {
    return (
      <div className="mt-0.5 shrink-0">
        <GlassIconTile icon={Folder} tone="emerald" variant="jewel" size="sm" className="h-9 w-9" />
      </div>
    );
  }
  return (
    <div className="mt-0.5 shrink-0">
      <GlassIconTile icon={Link2} tone="sapphire" variant="jewel" size="sm" className="h-9 w-9" />
    </div>
  );
}

import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  Bell,
  CheckCircle2,
  Copy,
  KeyRound,
  Loader2,
  LogIn,
  RefreshCw,
  Server,
  Settings,
  Share2,
  ShieldAlert,
  X,
  XCircle
} from 'lucide-react';
import { toast } from 'sonner';
import { GlassSheet } from '../components/GlassSheet';
import { SelectMenu } from '../components/SelectMenu';
import { GlassIconTile } from '../components/ServiceAvatar';
import { SpringSegmented } from '../components/native/NativePrimitives';
import {
  ACTION_LABELS,
  api,
  copyText,
  fmtNum,
  fmtRelativeTime,
  fmtTime,
  RESULT_LABELS
} from '../lib/api';
import type { GlassTone } from '../lib/icons';
import { useKeyway } from '../lib/store';
import type { AuditEvent } from '../lib/types';

const PAGE_SIZE = 25;

interface AuditResponse {
  events?: AuditEvent[];
  total?: number;
  limit?: number;
  offset?: number;
  actions?: string[];
}

const RESULT_TABS: Array<{ value: string; label: string }> = [
  { value: '', label: '全部' },
  { value: 'ok', label: '成功' },
  { value: 'failed', label: '失败' },
  { value: 'denied', label: '拒绝' }
];

export function LogsView() {
  const { searchQuery, setSearchQuery } = useKeyway();

  const [debouncedQ, setDebouncedQ] = useState(searchQuery.trim());
  const [resultFilter, setResultFilter] = useState('');
  const [actionFilter, setActionFilter] = useState('');
  const [since, setSince] = useState('');

  const [events, setEvents] = useState<AuditEvent[]>([]);
  const [total, setTotal] = useState<number | null>(null);
  const [availableActions, setAvailableActions] = useState<string[]>([]);
  const [loadingInitial, setLoadingInitial] = useState(true);
  const [loadingMore, setLoadingMore] = useState(false);
  const [hasMore, setHasMore] = useState(false);
  const [error, setError] = useState('');
  const [loadMoreError, setLoadMoreError] = useState('');
  const [selectedEvent, setSelectedEvent] = useState<AuditEvent | null>(null);

  const reqSeqRef = useRef(0);
  const offsetRef = useRef(0);
  const loadingMoreRef = useRef(false);
  const sentinelRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    const trimmed = searchQuery.trim();
    const timer = window.setTimeout(() => {
      setDebouncedQ(trimmed);
    }, 200);
    return () => clearTimeout(timer);
  }, [searchQuery]);

  const buildQuery = useCallback(
    (offset: number) => {
      const params = new URLSearchParams();
      params.set('limit', String(PAGE_SIZE));
      params.set('offset', String(offset));
      if (debouncedQ) params.set('q', debouncedQ);
      if (resultFilter) params.set('result', resultFilter);
      if (actionFilter) params.set('action', actionFilter);
      if (since) params.set('since', since);
      return `/_/api/audit?${params.toString()}`;
    },
    [debouncedQ, resultFilter, actionFilter, since]
  );

  const loadFirstPage = useCallback(
    async (notify = false) => {
      const seq = ++reqSeqRef.current;
      loadingMoreRef.current = false;
      offsetRef.current = 0;
      setLoadingInitial(true);
      setLoadingMore(false);
      setError('');
      setLoadMoreError('');

      try {
        const data = await api<AuditResponse>(buildQuery(0));
        if (seq !== reqSeqRef.current) return;
        const batch = data.events || [];
        const nextTotal = typeof data.total === 'number' ? data.total : batch.length;
        setEvents(batch);
        setTotal(nextTotal);
        offsetRef.current = batch.length;
        setHasMore(batch.length > 0 && batch.length < nextTotal);
        if (Array.isArray(data.actions) && data.actions.length > 0) {
          setAvailableActions(data.actions);
        }
        if (notify) toast.success('已刷新安全与操作日志');
      } catch (err: any) {
        if (seq !== reqSeqRef.current) return;
        const msg = err?.message || '未知错误';
        setError(msg);
        toast.error(`加载日志失败：${msg}`);
      } finally {
        if (seq === reqSeqRef.current) setLoadingInitial(false);
      }
    },
    [buildQuery]
  );

  const loadMore = useCallback(async () => {
    if (loadingMoreRef.current || !hasMore || loadingInitial) return;
    const seq = reqSeqRef.current;
    const nextOffset = offsetRef.current;

    loadingMoreRef.current = true;
    setLoadingMore(true);
    setLoadMoreError('');

    try {
      const data = await api<AuditResponse>(buildQuery(nextOffset));
      if (seq !== reqSeqRef.current) return;

      const batch = data.events || [];
      const nextTotal = typeof data.total === 'number' ? data.total : total ?? nextOffset + batch.length;
      const advancedOffset = nextOffset + batch.length;
      offsetRef.current = advancedOffset;
      setTotal(nextTotal);

      setEvents((prev) => {
        if (batch.length === 0) return prev;
        const seen = new Set(prev.map((ev) => ev.id));
        const unique = batch.filter((ev) => !seen.has(ev.id));
        return unique.length > 0 ? [...prev, ...unique] : prev;
      });

      setHasMore(batch.length > 0 && advancedOffset < nextTotal);
    } catch (err: any) {
      if (seq !== reqSeqRef.current) return;
      const msg = err?.message || '加载更多失败';
      setLoadMoreError(msg);
    } finally {
      if (seq === reqSeqRef.current) {
        loadingMoreRef.current = false;
        setLoadingMore(false);
      }
    }
  }, [buildQuery, hasMore, loadingInitial, total]);

  useEffect(() => {
    void loadFirstPage(false);
  }, [loadFirstPage]);

  useEffect(() => {
    const node = sentinelRef.current;
    if (!node || !hasMore || loadingInitial || loadMoreError) return;

    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((entry) => entry.isIntersecting)) {
          void loadMore();
        }
      },
      { rootMargin: '240px 0px' }
    );
    observer.observe(node);
    return () => observer.disconnect();
  }, [hasMore, loadingInitial, loadMoreError, loadMore]);

  const hasActiveFilters = Boolean(debouncedQ || resultFilter || actionFilter || since);
  const remaining = total !== null ? Math.max(0, total - events.length) : 0;

  const resetFilters = () => {
    setSearchQuery('');
    setDebouncedQ('');
    setResultFilter('');
    setActionFilter('');
    setSince('');
  };

  const actionOptions = useMemo(
    () => [
      { value: '', label: '全部动作' },
      ...availableActions.map((act) => ({ value: act, label: ACTION_LABELS[act] || act }))
    ],
    [availableActions]
  );

  const sinceOptions = useMemo(
    () => [
      { value: '', label: '全部时间' },
      { value: '1h', label: '近 1 小时' },
      { value: '24h', label: '近 24 小时' },
      { value: '168h', label: '近 7 天' },
      { value: '720h', label: '近 30 天' }
    ],
    []
  );

  return (
    <div className="mx-auto w-full max-w-[var(--size-container-max)] space-y-5">
      {/* Desktop Header */}
      <section className="kw-surface hidden flex-wrap items-center justify-between gap-3 rounded-[var(--radius-lg)] px-5 py-4 lg:flex">
        <div className="flex flex-wrap items-center gap-2.5">
          <h1 className="text-xl font-semibold tracking-tight text-[var(--color-text-primary)]">
            安全与操作日志
          </h1>
          <span className="rounded-full bg-[var(--color-bg-subtle)] px-2.5 py-0.5 font-mono text-xs font-medium text-[var(--color-text-secondary)] tabular">
            {total === null ? '…' : `${fmtNum(total)} 条`}
          </span>
        </div>

        <button
          type="button"
          disabled={loadingInitial}
          onClick={() => void loadFirstPage(true)}
          aria-label="刷新日志"
          className="kw-btn-sec h-9 rounded-full px-4 text-sm"
        >
          <RefreshCw className={`h-3.5 w-3.5 ${loadingInitial ? 'animate-spin' : ''}`} />
          <span>刷新</span>
        </button>
      </section>

      {/* Filter Bar (Clean Liquid Glass Pill Bar + Symmetrical Mobile Dropdowns) */}
      <div className="relative z-30 flex flex-col gap-2.5 sm:flex-row sm:items-center sm:justify-between">
        <div className="no-scrollbar max-w-full overflow-x-auto">
          <SpringSegmented
            layoutId="kw-logs-result-filter"
            ariaLabel="按结果筛选"
            value={resultFilter}
            onChange={setResultFilter}
            options={RESULT_TABS}
            className="w-full justify-between sm:w-auto"
          />
        </div>

        <div className="grid w-full grid-cols-2 items-center gap-2 sm:flex sm:w-auto">
          {availableActions.length > 0 && (
            <SelectMenu
              ariaLabel="按事件动作筛选"
              value={actionFilter}
              onChange={setActionFilter}
              options={actionOptions}
              align="right"
              fullWidth
              className="sm:w-auto"
            />
          )}

          <SelectMenu
            ariaLabel="时间范围"
            value={since}
            onChange={setSince}
            options={sinceOptions}
            align="right"
            fullWidth
            className="sm:w-auto"
          />

          {hasActiveFilters && (
            <button
              type="button"
              onClick={resetFilters}
              className="kw-btn-sec col-span-2 h-11 rounded-full px-3.5 text-[var(--font-size-meta)] sm:col-span-1 md:h-9"
            >
              <X className="h-3.5 w-3.5" />
              <span>重置</span>
            </button>
          )}
        </div>
      </div>

      {/* Audit Log List */}
      <div className="kw-surface overflow-hidden rounded-[var(--radius-lg)]">
        {error && events.length === 0 ? (
          <div className="p-8 text-center" role="alert">
            <p className="text-sm font-medium text-[var(--color-accent-danger)]">{error}</p>
            <button
              type="button"
              onClick={() => void loadFirstPage(false)}
              className="kw-btn-primary mt-3 h-9 px-4 text-sm"
            >
              重试
            </button>
          </div>
        ) : loadingInitial && events.length === 0 ? (
          <div className="divide-y divide-[var(--color-border-subtle)]" aria-label="正在加载日志">
            {[0, 1, 2, 3, 4, 5].map((n) => (
              <div key={n} className="flex items-center gap-3 px-4 py-3">
                <div className="h-8 w-8 shrink-0 rounded-[var(--radius-sm)] bg-[var(--color-bg-subtle)]" />
                <div className="flex-1 space-y-1.5">
                  <div className="h-3.5 w-36 rounded bg-[var(--color-bg-subtle)]" />
                  <div className="h-3 w-56 rounded bg-[var(--color-bg-subtle)]" />
                </div>
                <div className="h-5 w-10 shrink-0 rounded bg-[var(--color-bg-subtle)]" />
              </div>
            ))}
          </div>
        ) : events.length === 0 ? (
          <div className="p-10 text-center">
            <p className="text-sm font-semibold text-[var(--color-text-primary)]">
              {debouncedQ ? `没有匹配「${debouncedQ}」的日志记录` : '当前筛选条件下暂无事件记录'}
            </p>
            <p className="mt-1 text-[var(--font-size-meta)] text-[var(--color-text-secondary)]">
              {hasActiveFilters ? '可尝试放宽时间范围或清除筛选条件。' : '登录、配置变更与安全拒绝等记录会自动汇集于此。'}
            </p>
            {hasActiveFilters && (
              <button
                type="button"
                onClick={resetFilters}
                className="kw-btn-primary mt-4 h-9 px-4 text-sm"
              >
                清除全部筛选
              </button>
            )}
          </div>
        ) : (
          <>
            <div className="divide-y divide-[var(--color-border-subtle)]">
              {events.map((ev) => {
                const isOk = ev.result === 'ok';
                const isDenied = ev.result === 'denied';
                return (
                  <button
                    key={ev.id}
                    type="button"
                    onClick={() => setSelectedEvent(ev)}
                    className="flex min-h-14 w-full cursor-pointer items-center gap-3 px-4 py-2.5 text-left transition-colors hover:bg-[var(--color-bg-canvas)]"
                  >
                    <EventGlyph action={ev.action} result={ev.result} />
                    <div className="min-w-0 flex-1">
                      <div className="flex items-center justify-between gap-2">
                        <span className="truncate text-sm font-medium text-[var(--color-text-primary)]">
                          {ACTION_LABELS[ev.action] || ev.action}
                        </span>
                        <span
                          title={fmtTime(ev.time)}
                          className="shrink-0 font-mono text-xs text-[var(--color-text-muted)] tabular"
                        >
                          {fmtRelativeTime(ev.time)}
                        </span>
                      </div>
                      <div className="mt-0.5 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-xs text-[var(--color-text-muted)]">
                        {ev.target && (
                          <span className="truncate font-mono text-[var(--color-text-secondary)]">{ev.target}</span>
                        )}
                        {ev.ip && <span className="font-mono">{ev.ip}</span>}
                      </div>
                      {ev.detail && (
                        <p className="mt-0.5 line-clamp-2 break-words text-xs leading-snug text-[var(--color-text-muted)]">
                          {ev.detail}
                        </p>
                      )}
                    </div>
                    <span
                      className={`shrink-0 rounded-full px-2.5 py-0.5 text-xs font-semibold ${
                        isOk
                          ? 'bg-[var(--color-accent-ok-soft)] text-[var(--color-accent-ok)]'
                          : isDenied
                            ? 'bg-[var(--color-accent-warn-soft)] text-[var(--color-accent-warn)]'
                            : 'bg-[var(--color-accent-danger-soft)] text-[var(--color-accent-danger)]'
                      }`}
                    >
                      {RESULT_LABELS[ev.result] || ev.result}
                    </span>
                  </button>
                );
              })}
            </div>

            {/* Lazy-Load Sentinel & Footer */}
            <div
              ref={sentinelRef}
              className="flex flex-wrap items-center justify-between gap-2 border-t border-[var(--color-border-subtle)] bg-[var(--color-bg-canvas)] px-4 py-2.5 text-xs text-[var(--color-text-muted)] tabular"
            >
              <span className="font-mono">
                已加载 {fmtNum(events.length)}
                {total !== null ? ` / 共 ${fmtNum(total)} 条` : ' 条'}
              </span>

              {loadingMore ? (
                <span className="inline-flex items-center gap-1.5 text-[var(--color-text-secondary)]">
                  <Loader2 className="h-3.5 w-3.5 animate-spin text-[var(--color-accent-primary)]" />
                  <span>正在加载更多…</span>
                </span>
              ) : loadMoreError ? (
                <div className="flex items-center gap-2">
                  <span className="text-[var(--color-accent-danger)]">{loadMoreError}</span>
                  <button
                    type="button"
                    onClick={() => void loadMore()}
                    className="kw-btn-sec h-8 px-3 text-xs"
                  >
                    重试
                  </button>
                </div>
              ) : hasMore ? (
                <button
                  type="button"
                  onClick={() => void loadMore()}
                  className="kw-btn-sec h-8 px-3 text-xs"
                >
                  加载更多{remaining > 0 ? `（剩余 ${fmtNum(remaining)} 条）` : ''}
                </button>
              ) : (
                <span>已显示全部记录</span>
              )}
            </div>
          </>
        )}
      </div>

      {/* Event Detail Sheet */}
      <GlassSheet
        open={Boolean(selectedEvent)}
        onOpenChange={(v) => {
          if (!v) setSelectedEvent(null);
        }}
        title={selectedEvent ? ACTION_LABELS[selectedEvent.action] || selectedEvent.action : ''}
        subtitle={selectedEvent ? fmtTime(selectedEvent.time) : ''}
        maxWidthClass="max-w-[var(--kw-modal-w-sm)]"
      >
        {selectedEvent && (
          <div className="space-y-3.5">
            <div className="kw-surface divide-y divide-[var(--color-border-subtle)] overflow-hidden rounded-[var(--radius-md)]">
              <DetailRow k="记录 ID" v={`#${selectedEvent.id}`} mono />
              <DetailRow k="事件动作" v={selectedEvent.action} mono />
              <DetailRow k="执行结果" v={RESULT_LABELS[selectedEvent.result] || selectedEvent.result} />
              <DetailRow k="目标对象" v={selectedEvent.target || '—'} mono />
              <DetailRow k="来源 IP" v={selectedEvent.ip || '—'} mono />
              <DetailRow k="发生时间" v={fmtTime(selectedEvent.time)} mono />
            </div>
            {selectedEvent.detail && (
              <div className="kw-surface overflow-hidden rounded-[var(--radius-md)]">
                <div className="flex items-center justify-between border-b border-[var(--color-border-subtle)] px-3.5 py-2">
                  <span className="text-xs font-medium text-[var(--color-text-secondary)]">完整详情</span>
                  <button
                    type="button"
                    onClick={() => void copyText(selectedEvent.detail, '已复制详情')}
                    className="kw-btn-ghost h-7 px-2 text-xs text-[var(--color-accent-primary)]"
                  >
                    <Copy className="h-3 w-3" />
                    <span>复制</span>
                  </button>
                </div>
                <pre className="overflow-x-auto p-3.5 font-mono text-xs leading-relaxed text-[var(--color-text-primary)]">
                  {selectedEvent.detail}
                </pre>
              </div>
            )}
          </div>
        )}
      </GlassSheet>
    </div>
  );
}

function EventGlyph({ action, result }: { action: string; result: string }) {
  if (result === 'failed') {
    return <GlassIconTile icon={XCircle} tone="rose" variant="frosted" size="sm" className="h-8 w-8" />;
  }
  if (result === 'denied') {
    return <GlassIconTile icon={ShieldAlert} tone="amber" variant="frosted" size="sm" className="h-8 w-8" />;
  }
  let Icon = CheckCircle2;
  let tone: GlassTone = 'emerald';
  if (action.startsWith('push_')) {
    Icon = Bell;
    tone = 'sapphire';
  } else if (action.startsWith('service_')) {
    Icon = Server;
    tone = 'indigo';
  } else if (action.startsWith('share_')) {
    Icon = Share2;
    tone = 'teal';
  } else if (action.includes('login') || action.includes('passkey') || action.includes('2fa')) {
    Icon = LogIn;
    tone = 'violet';
  } else if (action.includes('token') || action.includes('password')) {
    Icon = KeyRound;
    tone = 'amber';
  } else if (action.includes('settings')) {
    Icon = Settings;
    tone = 'slate';
  }

  return <GlassIconTile icon={Icon} tone={tone} variant="frosted" size="sm" className="h-8 w-8" />;
}

function DetailRow({ k, v, mono }: { k: string; v: string; mono?: boolean }) {
  return (
    <div className="flex items-center justify-between gap-4 px-3.5 py-2.5">
      <span className="text-[var(--font-size-meta)] text-[var(--color-text-muted)]">{k}</span>
      <span className={`truncate text-[var(--font-size-meta)] text-[var(--color-text-primary)] ${mono ? 'font-mono' : ''}`}>
        {v}
      </span>
    </div>
  );
}

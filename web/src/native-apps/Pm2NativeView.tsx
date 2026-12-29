import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Preloader } from '../components/ui/Spinner';
import {
  Copy,
  Play,
  RotateCw,
  Search,
  Square,
  Trash2,
  X
} from 'lucide-react';
import { toast } from 'sonner';
import { GlassIconTile } from '../components/service/ServiceAvatar';
import { copyText } from '../lib/api';
import { triggerHaptic } from '../lib/haptics';
import type { GlassTone } from '../lib/icons';
import { useOverlayActions } from '../lib/store';
import {
  InsetGroup,
  InsetRow,
  NativePushLayer,
  PullToRefresh,
  SpringSegmented,
  SwipeActionRow,
  type SwipeAction
} from '../components/ui/NativePrimitives';
import type { NativeModuleProps } from './types';

interface Pm2Service {
  pmId: number;
  name: string;
  pid: number;
  status: string;
  cpu: number;
  memory: number;
  uptimeMs: number;
  restarts: number;
  cwd: string;
  script: string;
  autorestart: boolean;
  cronRestart: string | null;
  ports: number[];
  protected: boolean;
}

interface Pm2Snapshot {
  ts: number;
  host: {
    hostname: string;
    platform: string;
    cpus: number;
    loadAvg: number[];
    totalMem: number;
    freeMem: number;
    uptimeSec: number;
  };
  totals: {
    all: number;
    online: number;
    stopped: number;
    errored: number;
    cpu: number;
    memory: number;
  };
  services: Pm2Service[];
}

type FilterKind = 'all' | 'online' | 'alert' | 'stopped';

const AVATAR_TONES: GlassTone[] = ['obsidian', 'sapphire', 'emerald', 'indigo', 'teal', 'amber', 'violet'];

function hashTone(name: string): GlassTone {
  let h = 0;
  for (let i = 0; i < name.length; i++) h = ((h << 5) - h + name.charCodeAt(i)) | 0;
  return AVATAR_TONES[Math.abs(h) % AVATAR_TONES.length];
}

function fmtBytes(n: number): string {
  if (!n || n <= 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let idx = 0;
  let v = n;
  while (v >= 1024 && idx < units.length - 1) {
    v /= 1024;
    idx++;
  }
  return `${v >= 100 ? v.toFixed(0) : v.toFixed(1)} ${units[idx]}`;
}

function fmtDuration(ms: number): string {
  if (!ms || ms <= 0) return '—';
  const s = Math.floor(ms / 1000);
  const d = Math.floor(s / 86400);
  const h = Math.floor((s % 86400) / 3600);
  const m = Math.floor((s % 3600) / 60);
  if (d > 0) return `${d}d ${h}h`;
  if (h > 0) return `${h}h ${m}m`;
  if (m > 0) return `${m}m ${s % 60}s`;
  return `${s}s`;
}

function statusInfo(s: Pm2Service): { label: string; dot: string; tone: string } {
  if (s.status === 'online') return { label: '运行中', dot: 'bg-emerald-500', tone: 'text-[var(--t-ok)]' };
  if (s.status === 'errored') return { label: '异常', dot: 'bg-red-500', tone: 'text-[var(--t-danger)]' };
  if (s.status === 'waiting restart' || s.status === 'launching' || s.status === 'stopping') {
    return { label: s.status === 'launching' ? '启动中' : s.status === 'stopping' ? '停止中' : '等待重启', dot: 'bg-amber-500', tone: 'text-[var(--t-warn)]' };
  }
  if (s.status === 'stopped' && s.cronRestart) {
    return { label: '定时待命', dot: 'bg-slate-400', tone: 'text-[var(--t-text-muted)]' };
  }
  return { label: s.status === 'stopped' ? '已停止' : s.status, dot: 'bg-slate-400', tone: 'text-[var(--t-text-muted)]' };
}

const MAX_LOG_CHARS = 200_000;

/**
 * Safely extracts plain text from optional upstream HTML log chunks without ever
 * attaching HTML to the live DOM or executing inline event handlers.
 */
function safeHtmlToPlainText(rawHtml: string): string {
  if (!rawHtml) return '';
  if (typeof DOMParser !== 'undefined') {
    const doc = new DOMParser().parseFromString(rawHtml, 'text/html');
    return doc.body?.textContent || '';
  }
  return rawHtml.replace(/<[^>]*>/g, '');
}

function appendBoundedLog(prev: string, chunk: string): string {
  const combined = prev + chunk;
  return combined.length > MAX_LOG_CHARS ? combined.slice(combined.length - MAX_LOG_CHARS) : combined;
}

export function Pm2NativeView({
  service,
  basePath,
  active,
  reloadTick,
  backSignal,
  onNavChange
}: NativeModuleProps) {
  const { confirm } = useOverlayActions();
  const [snap, setSnap] = useState<Pm2Snapshot | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [live, setLive] = useState(true);
  const [filter, setFilter] = useState<FilterKind>('all');
  const [query, setQuery] = useState('');
  const [busySet, setBusySet] = useState<Set<string>>(() => new Set());
  const [selectedName, setSelectedName] = useState<string | null>(null);

  // Detail / Log state (strictly plain text — zero raw HTML injection)
  const [logType, setLogType] = useState<'out' | 'err'>('out');
  const [logLive, setLogLive] = useState(true);
  const [logFilter, setLogFilter] = useState('');
  const [logPath, setLogPath] = useState('—');
  const [logPlain, setLogPlain] = useState('');
  const [logLoading, setLogLoading] = useState(false);
  const logBodyRef = useRef<HTMLDivElement | null>(null);
  const logEsRef = useRef<EventSource | null>(null);
  const logReqSeqRef = useRef(0);
  const lastBackRef = useRef(backSignal);

  const apiJson = useCallback(
    async <T,>(rel: string, init?: RequestInit): Promise<T> => {
      const res = await fetch(`${basePath}/${rel}`, init);
      const body = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(body.error || res.statusText || `HTTP ${res.status}`);
      return body as T;
    },
    [basePath]
  );

  const fetchSnapshot = useCallback(
    async (force = false) => {
      try {
        const data = await apiJson<Pm2Snapshot>(`api/services${force ? '?force=1' : ''}`);
        setSnap(data);
        setError(null);
      } catch (e: any) {
        setError(e.message || '加载失败');
      } finally {
        setLoading(false);
      }
    },
    [apiJson]
  );

  useEffect(() => {
    if (!active) return;
    void fetchSnapshot(false);
    const es = new EventSource(`${basePath}/api/stream`);
    es.onopen = () => setLive(true);
    es.onerror = () => setLive(false);
    es.addEventListener('snapshot', (ev: MessageEvent) => {
      try {
        setSnap(JSON.parse(ev.data));
        setError(null);
        setLoading(false);
      } catch {
        // ignore
      }
    });
    return () => es.close();
  }, [active, basePath, fetchSnapshot]);

  useEffect(() => {
    if (reloadTick > 0) void fetchSnapshot(true);
  }, [reloadTick, fetchSnapshot]);

  useEffect(() => {
    if (backSignal !== lastBackRef.current) {
      lastBackRef.current = backSignal;
      if (selectedName) setSelectedName(null);
    }
  }, [backSignal, selectedName]);

  useEffect(() => {
    if (selectedName) {
      onNavChange({ subTitle: selectedName, canBack: true, backLabel: '进程列表' });
    } else {
      onNavChange({ subTitle: snap?.host.hostname, canBack: false });
    }
  }, [selectedName, snap?.host.hostname, onNavChange]);

  const runAction = useCallback(
    async (name: string, action: 'start' | 'stop' | 'restart') => {
      if (action === 'stop') {
        const ok = await confirm({
          title: `停止服务 ${name}`,
          message: `确认要停止 PM2 进程「${name}」吗？之后可随时点击启动恢复。`,
          confirmLabel: '确认停止',
          danger: true
        });
        if (!ok) return;
      }
      setBusySet((prev) => new Set(prev).add(name));
      try {
        const res = await apiJson<{ snapshot?: Pm2Snapshot }>(
          `api/services/${encodeURIComponent(name)}/${action}`,
          { method: 'POST' }
        );
        triggerHaptic('success');
        const label = action === 'restart' ? '已重启' : action === 'stop' ? '已停止' : '已启动';
        toast.success(`${name} ${label}`);
        if (res.snapshot) setSnap(res.snapshot);
        else await fetchSnapshot(true);
      } catch (e: any) {
        triggerHaptic('error');
        toast.error(e.message || '操作失败');
      } finally {
        setBusySet((prev) => {
          const next = new Set(prev);
          next.delete(name);
          return next;
        });
      }
    },
    [apiJson, confirm, fetchSnapshot]
  );

  // Load snapshot logs for selected service (SSE lifecycle is owned exclusively by the effect below)
  const loadLogs = useCallback(async () => {
    if (!selectedName) return;
    const seq = ++logReqSeqRef.current;
    setLogLoading(true);
    try {
      const res = await apiJson<{ path: string; size: number; html?: string; plain?: string }>(
        `api/services/${encodeURIComponent(selectedName)}/logs?lines=240&type=${logType}`
      );
      if (seq !== logReqSeqRef.current) return;
      setLogPath(`${res.path} · ${fmtBytes(res.size)}`);
      const text = res.plain ?? safeHtmlToPlainText(res.html || '');
      setLogPlain(text.length > MAX_LOG_CHARS ? text.slice(text.length - MAX_LOG_CHARS) : text);
    } catch (e: any) {
      if (seq !== logReqSeqRef.current) return;
      setLogPlain(`日志读取失败：${e.message}`);
    } finally {
      if (seq === logReqSeqRef.current) setLogLoading(false);
    }
  }, [apiJson, selectedName, logType]);

  useEffect(() => {
    if (!selectedName) {
      logEsRef.current?.close();
      logEsRef.current = null;
      return;
    }
    void loadLogs();
  }, [selectedName, logType, loadLogs]);

  useEffect(() => {
    logEsRef.current?.close();
    logEsRef.current = null;
    if (!active || !selectedName || !logLive) return;
    const es = new EventSource(
      `${basePath}/api/services/${encodeURIComponent(selectedName)}/logs/stream?type=${logType}`
    );
    logEsRef.current = es;
    es.addEventListener('chunk', (ev: MessageEvent) => {
      try {
        const d = JSON.parse(ev.data) as { plain?: string; html?: string };
        const plainAdd = typeof d.plain === 'string' ? d.plain : d.html ? safeHtmlToPlainText(d.html) : '';
        if (plainAdd) {
          setLogPlain((prev) => appendBoundedLog(prev, plainAdd));
        }
      } catch {
        // ignore
      }
    });
    return () => {
      es.close();
      logEsRef.current = null;
    };
  }, [active, basePath, selectedName, logType, logLive]);

  useEffect(() => {
    if (logBodyRef.current) {
      logBodyRef.current.scrollTop = logBodyRef.current.scrollHeight;
    }
  }, [logPlain, logFilter]);

  const selectedSvc = useMemo(
    () => (selectedName && snap ? snap.services.find((s) => s.name === selectedName) || null : null),
    [selectedName, snap]
  );

  const filteredServices = useMemo(() => {
    if (!snap) return [];
    const q = query.trim().toLowerCase();
    return snap.services.filter((s) => {
      if (filter === 'online' && s.status !== 'online') return false;
      if (filter === 'stopped' && s.status !== 'stopped') return false;
      if (filter === 'alert' && !(s.status === 'errored' || s.status === 'waiting restart' || s.restarts >= 20)) {
        return false;
      }
      if (q) {
        const hay = `${s.name} ${s.cwd} ${s.ports.join(' ')} ${s.status}`.toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    });
  }, [snap, filter, query]);

  const daemonStats = useMemo(() => {
    if (!snap) return { pct: 100, online: 0, total: 0 };
    const daemons = snap.services.filter((s) => !(s.cronRestart && !s.autorestart));
    const online = daemons.filter((s) => s.status === 'online').length;
    const pct = daemons.length ? Math.round((online / daemons.length) * 100) : 100;
    return { pct, online, total: daemons.length };
  }, [snap]);

  const filteredLogText = useMemo(() => {
    const kw = logFilter.trim().toLowerCase();
    if (!kw) return null;
    const matched = logPlain.split('\n').filter((l) => l.toLowerCase().includes(kw));
    return matched.length ? matched.join('\n') : '（没有匹配关键字的日志行）';
  }, [logFilter, logPlain]);

  const handleFlushLogs = async () => {
    if (!selectedName) return;
    try {
      await apiJson(`api/services/${encodeURIComponent(selectedName)}/flush`, { method: 'POST' });
      triggerHaptic('light');
      toast.success(`已清空 ${selectedName} 日志`);
      void loadLogs();
    } catch (e: any) {
      toast.error(`清空失败：${e.message}`);
    }
  };

  return (
    <div className="relative flex min-h-0 flex-1 flex-col overflow-hidden bg-[var(--t-bg-canvas)]">
      {/* Level 1: Service List */}
      <PullToRefresh onRefresh={() => fetchSnapshot(true)}>
        <div className="mx-auto w-full max-w-[var(--size-container-max)] px-4 pt-3 pb-8 lg:px-6 lg:pt-5">
          {/* Compact Native Telemetry Bar */}
          <div className="kw-surface mb-4 rounded-[var(--radius-md)] p-4">
            <div className="flex items-center justify-between gap-2">
              <div className="flex min-w-0 items-center gap-2">
                <span
                  className={`h-2.5 w-2.5 shrink-0 rounded-full ${
                    (snap?.totals.errored ?? 0) > 0
                      ? 'bg-red-500 ring-2 ring-red-500/20'
                      : daemonStats.pct === 100
                        ? 'bg-emerald-500 ring-2 ring-emerald-500/20'
                        : 'bg-amber-500 ring-2 ring-amber-500/20'
                  }`}
                />
                <span className="truncate text-base font-semibold tracking-tight text-[var(--t-text-primary)]">
                  {snap
                    ? snap.totals.errored > 0
                      ? `${snap.totals.errored} 项异常`
                      : daemonStats.online === daemonStats.total
                        ? '全部常驻服务稳定'
                        : `${daemonStats.online}/${daemonStats.total} 常驻在线`
                    : '正在连接进程脉搏…'}
                </span>
              </div>
              <span
                className={`inline-flex shrink-0 items-center gap-1.5 rounded-full px-2.5 py-0.5 text-xs font-medium ${
                  live ? 'bg-emerald-500/[0.10] text-[var(--t-ok)]' : 'bg-amber-500/[0.12] text-[var(--t-warn)]'
                }`}
              >
                <span className={`h-1.5 w-1.5 rounded-full ${live ? 'bg-emerald-500' : 'bg-amber-500'}`} />
                {live ? '实时' : '重连中'}
              </span>
            </div>

            {snap && (
              <div className="mt-3.5 grid grid-cols-2 gap-2.5 border-t border-[var(--t-border-subtle)] pt-3.5 sm:grid-cols-4">
                <div className="rounded-[var(--radius-sm)] border border-[var(--t-border-subtle)] bg-[var(--color-bg-subtle)] px-3 py-2">
                  <div className="text-xs text-[var(--t-text-muted)]">在线 / 总计</div>
                  <div className="mt-0.5 font-mono text-base font-semibold text-[var(--t-text-primary)] tabular">
                    {snap.totals.online} / {snap.totals.all}
                  </div>
                </div>
                <div className="rounded-[var(--radius-sm)] border border-[var(--t-border-subtle)] bg-[var(--color-bg-subtle)] px-3 py-2">
                  <div className="text-xs text-[var(--t-text-muted)]">PM2 内存</div>
                  <div className="mt-0.5 font-mono text-base font-semibold text-[var(--t-text-primary)] tabular">
                    {fmtBytes(snap.totals.memory)}
                  </div>
                </div>
                <div className="rounded-[var(--radius-sm)] border border-[var(--t-border-subtle)] bg-[var(--color-bg-subtle)] px-3 py-2">
                  <div className="text-xs text-[var(--t-text-muted)]">聚合 CPU</div>
                  <div className="mt-0.5 font-mono text-base font-semibold text-[var(--t-text-primary)] tabular">
                    {snap.totals.cpu.toFixed(1)}%
                  </div>
                </div>
                <div className="rounded-[var(--radius-sm)] border border-[var(--t-border-subtle)] bg-[var(--color-bg-subtle)] px-3 py-2">
                  <div className="text-xs text-[var(--t-text-muted)]">负载 (1/5/15m)</div>
                  <div className="mt-0.5 truncate font-mono text-sm font-semibold text-[var(--t-text-primary)] tabular">
                    {snap.host.loadAvg.map((v) => Number(v).toFixed(1)).join('/')}
                  </div>
                </div>
              </div>
            )}
          </div>

          {/* Search & Segmented Filter */}
          <div className="mb-4 flex flex-col gap-2.5 sm:flex-row sm:items-center sm:justify-between">
            <div className="relative flex-1 sm:max-w-xs">
              <Search className="pointer-events-none absolute top-1/2 left-3 h-3.5 w-3.5 -translate-y-1/2 text-[var(--t-text-muted)]" />
              <input
                type="search"
                enterKeyHint="search"
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder="搜索服务名、端口或路径…"
                className="kw-search-input pr-8 pl-8.5"
              />
              {query && (
                <button
                  type="button"
                  onClick={() => setQuery('')}
                  aria-label="清空搜索"
                  className="kw-btn-ghost absolute top-1/2 right-1.5 h-6 w-6 -translate-y-1/2"
                >
                  <X className="h-3.5 w-3.5" />
                </button>
              )}
            </div>

            <SpringSegmented<FilterKind>
              layoutId={`pm2-filter-${service.id}`}
              value={filter}
              onChange={setFilter}
              ariaLabel="服务状态筛选"
              options={[
                { value: 'all', label: '全部' },
                { value: 'online', label: '运行中' },
                { value: 'alert', label: '异常' },
                { value: 'stopped', label: '已停止' }
              ]}
            />
          </div>

          {/* Error / Loading / List */}
          {loading && !snap ? (
            <div className="flex items-center justify-center gap-2 py-12 text-sm text-[var(--t-text-muted)]">
              <Preloader className="h-4 w-4" />
              <span>加载 PM2 进程…</span>
            </div>
          ) : error && !snap ? (
            <div className="rounded-[var(--radius-md)] border border-red-200 bg-[var(--t-danger-soft)] p-4 text-sm text-[var(--t-danger)]">
              加载失败：{error}
            </div>
          ) : filteredServices.length === 0 ? (
            <div className="kw-surface rounded-[var(--radius-md)] py-10 text-center text-sm text-[var(--t-text-muted)]">
              没有匹配的进程
            </div>
          ) : (
            <InsetGroup
              header={snap ? `${snap.host.hostname} · ${snap.host.platform}` : '进程列表'}
              headerRight={`${filteredServices.length} 项 · 左滑快操作`}
            >
              {filteredServices.map((s) => {
                const st = statusInfo(s);
                const busy = busySet.has(s.name);
                const swipeActions: SwipeAction[] =
                  s.status === 'online'
                    ? [
                        {
                          key: 'restart',
                          label: '重启',
                          tone: 'primary',
                          icon: <RotateCw className="h-4 w-4" />,
                          onAction: () => void runAction(s.name, 'restart')
                        },
                        ...(!s.protected
                          ? [
                              {
                                key: 'stop',
                                label: '停止',
                                tone: 'danger' as const,
                                icon: <Square className="h-4 w-4" />,
                                onAction: () => void runAction(s.name, 'stop')
                              }
                            ]
                          : [])
                      ]
                    : [
                        {
                          key: 'start',
                          label: '启动',
                          tone: 'ok',
                          icon: <Play className="h-4 w-4" />,
                          onAction: () => void runAction(s.name, 'start')
                        }
                      ];

                return (
                  <SwipeActionRow
                    key={s.name}
                    actions={swipeActions}
                    disabled={busy}
                    onPress={() => {
                      triggerHaptic('selection');
                      setLogType('out');
                      setLogLive(true);
                      setLogFilter('');
                      setSelectedName(s.name);
                    }}
                  >
                    <InsetRow
                      lead={
                        <GlassIconTile
                          label={(s.name || 'P').slice(0, 1).toUpperCase()}
                          tone={hashTone(s.name)}
                          variant="jewel"
                          size="md"
                        />
                      }
                      title={s.name}
                      badge={
                        s.protected ? (
                          <span className="rounded-full bg-amber-500/[0.12] px-2 py-0.5 text-xs font-semibold leading-none text-amber-700">
                            保护
                          </span>
                        ) : undefined
                      }
                      subtitle={
                        <span className="font-mono text-xs tabular">
                          {s.ports.length > 0 ? (
                            <span className="text-[var(--t-accent)]">:{s.ports[0]}</span>
                          ) : (
                            <span>#{s.pmId}</span>
                          )}
                          {' · '}
                          {fmtDuration(s.uptimeMs)}
                          {s.restarts > 0 ? ` · ↺${s.restarts}` : ''}
                        </span>
                      }
                      after={
                        <div className="flex flex-col items-end gap-1">
                          <span
                            className={`inline-flex items-center gap-1.5 rounded-full px-2 py-0.5 text-xs font-semibold ${
                              s.status === 'online'
                                ? 'bg-emerald-500/[0.10] text-emerald-700'
                                : s.status === 'errored'
                                  ? 'bg-red-500/[0.10] text-red-600'
                                  : 'bg-slate-500/[0.08] text-[var(--t-text-muted)]'
                            }`}
                          >
                            <span className={`h-1.5 w-1.5 rounded-full ${st.dot}`} />
                            {st.label}
                          </span>
                          <span className="font-mono text-xs text-[var(--t-text-muted)] tabular">
                            {s.cpu.toFixed(1)}% · {fmtBytes(s.memory)}
                          </span>
                        </div>
                      }
                    />
                  </SwipeActionRow>
                );
              })}
            </InsetGroup>
          )}
        </div>
      </PullToRefresh>

      {/* Level 2: Pushed Service Detail + iOS 26 Liquid Glass Log Terminal */}
      <NativePushLayer
        open={Boolean(selectedName)}
        onBack={() => setSelectedName(null)}
        layerKey={`pm2-detail-${selectedName || 'none'}`}
      >
        {selectedSvc && (
          <div className="relative flex min-h-0 flex-1 flex-col bg-[var(--t-bg-canvas)]">
            {/* Elevated Metrics & Log Controls Card */}
            <div className="shrink-0 px-4 pt-3 pb-2">
              <div className="kw-surface mx-auto max-w-[var(--size-container-max)] rounded-[var(--radius-md)] p-3.5">
                <div className="grid grid-cols-4 gap-2">
                  <div className="rounded-[var(--radius-sm)] border border-[var(--t-border-subtle)] bg-[var(--color-bg-subtle)] px-2.5 py-2">
                    <div className="text-xs text-[var(--t-text-muted)]">CPU</div>
                    <div className="font-mono text-sm font-semibold tabular">{selectedSvc.cpu.toFixed(1)}%</div>
                  </div>
                  <div className="rounded-[var(--radius-sm)] border border-[var(--t-border-subtle)] bg-[var(--color-bg-subtle)] px-2.5 py-2">
                    <div className="text-xs text-[var(--t-text-muted)]">内存</div>
                    <div className="font-mono text-sm font-semibold tabular">{fmtBytes(selectedSvc.memory)}</div>
                  </div>
                  <div className="rounded-[var(--radius-sm)] border border-[var(--t-border-subtle)] bg-[var(--color-bg-subtle)] px-2.5 py-2">
                    <div className="text-xs text-[var(--t-text-muted)]">运行</div>
                    <div className="font-mono text-sm font-semibold tabular">{fmtDuration(selectedSvc.uptimeMs)}</div>
                  </div>
                  <div className="rounded-[var(--radius-sm)] border border-[var(--t-border-subtle)] bg-[var(--color-bg-subtle)] px-2.5 py-2">
                    <div className="text-xs text-[var(--t-text-muted)]">重启</div>
                    <div className="font-mono text-sm font-semibold tabular">{selectedSvc.restarts}</div>
                  </div>
                </div>

                {/* Log controls */}
                <div className="mt-3 flex flex-wrap items-center gap-2">
                  <SpringSegmented<'out' | 'err'>
                    layoutId={`pm2-logtype-${selectedSvc.name}`}
                    value={logType}
                    onChange={setLogType}
                    ariaLabel="日志通道"
                    options={[
                      { value: 'out', label: '标准输出' },
                      { value: 'err', label: '错误输出' }
                    ]}
                  />
                  <input
                    type="search"
                    enterKeyHint="search"
                    value={logFilter}
                    onChange={(e) => setLogFilter(e.target.value)}
                    placeholder="过滤关键字…"
                    className="kw-search-input h-9 min-w-36 flex-1 px-3 text-sm"
                  />
                  <button
                    type="button"
                    onClick={() => {
                      triggerHaptic('selection');
                      setLogLive((v) => !v);
                    }}
                    className={`inline-flex h-9 shrink-0 items-center gap-1.5 rounded-[var(--radius-sm)] px-3 kw-text-meta font-medium transition-colors ${
                      logLive
                        ? 'border border-emerald-600/20 bg-emerald-500/[0.10] text-[var(--t-ok)]'
                        : 'kw-btn-sec text-[var(--t-text-secondary)]'
                    }`}
                  >
                    <span className={`h-1.5 w-1.5 rounded-full ${logLive ? 'bg-emerald-500' : 'bg-slate-400'}`} />
                    追踪：{logLive ? '开' : '关'}
                  </button>
                  <button
                    type="button"
                    onClick={() => void copyText(logPlain, '日志已复制')}
                    className="kw-btn-sec h-9 px-3 kw-text-meta"
                    aria-label="复制日志"
                  >
                    <Copy className="h-3.5 w-3.5" />
                    <span className="hidden sm:inline">复制</span>
                  </button>
                  <button
                    type="button"
                    onClick={() => void handleFlushLogs()}
                    className="kw-btn-danger h-9 px-3 kw-text-meta"
                    aria-label="清空日志"
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                    <span className="hidden sm:inline">清空</span>
                  </button>
                </div>
                <div className="mt-2 truncate font-mono text-xs text-[var(--t-text-muted)]">
                  {logPath}
                </div>
              </div>
            </div>

            {/* Rounded macOS-style Terminal Log Card */}
            <div className="flex min-h-0 flex-1 flex-col px-4 pb-[var(--kw-safe-dock-pb)]">
              <div
                ref={logBodyRef}
                className="selectable kw-native-scroll mx-auto min-h-0 w-full max-w-[var(--size-container-max)] flex-1 overflow-y-auto rounded-[var(--radius-md)] border border-slate-900/20 bg-[var(--color-bg-terminal)] px-4 py-3.5 font-mono kw-text-meta leading-relaxed text-[var(--color-text-terminal)] shadow-[var(--shadow-popover)] break-words whitespace-pre-wrap"
              >
                {logLoading ? (
                  <span className="text-slate-400">正在加载日志…</span>
                ) : filteredLogText !== null ? (
                  filteredLogText
                ) : logPlain ? (
                  logPlain
                ) : (
                  <span className="text-slate-400">（暂无日志输出）</span>
                )}
              </div>
            </div>

            {/* Floating Liquid Glass Bottom Action Pill Dock */}
            <div
              className="pointer-events-none fixed inset-x-0 bottom-0 z-40 flex justify-center px-4"
              style={{ paddingBottom: 'max(10px, calc(env(safe-area-inset-bottom, 0px) - 6px))' }}
            >
              <div className="kw-liquid-glass pointer-events-auto flex w-full max-w-[var(--kw-modal-w-sm)] items-center gap-2 rounded-full p-1.5">
                {selectedSvc.status === 'online' ? (
                  <>
                    <button
                      type="button"
                      disabled={busySet.has(selectedSvc.name)}
                      onClick={() => void runAction(selectedSvc.name, 'restart')}
                      className="flex h-11 flex-1 items-center justify-center gap-1.5 rounded-full text-sm font-semibold text-white transition-transform active:scale-97 disabled:opacity-50"
                      style={{
                        background: 'linear-gradient(180deg, #2b303b 0%, #111318 100%)',
                        boxShadow: '0 4px 12px rgba(17, 19, 24, 0.22), inset 0 1px 0.5px rgba(255, 255, 255, 0.25)'
                      }}
                    >
                      <RotateCw className="h-4 w-4" />
                      <span>重启服务</span>
                    </button>
                    {!selectedSvc.protected && (
                      <button
                        type="button"
                        disabled={busySet.has(selectedSvc.name)}
                        onClick={() => void runAction(selectedSvc.name, 'stop')}
                        className="flex h-11 items-center justify-center gap-1.5 rounded-full bg-red-500/[0.12] px-5 text-sm font-semibold text-red-600 transition-transform active:scale-95 disabled:opacity-50"
                      >
                        <Square className="h-4 w-4" />
                        <span>停止</span>
                      </button>
                    )}
                  </>
                ) : (
                  <button
                    type="button"
                    disabled={busySet.has(selectedSvc.name)}
                    onClick={() => void runAction(selectedSvc.name, 'start')}
                    className="flex h-11 flex-1 items-center justify-center gap-1.5 rounded-full text-sm font-semibold text-white transition-transform active:scale-97 disabled:opacity-50"
                    style={{
                      background: 'linear-gradient(180deg, #2b303b 0%, #111318 100%)',
                      boxShadow: '0 4px 12px rgba(17, 19, 24, 0.22), inset 0 1px 0.5px rgba(255, 255, 255, 0.25)'
                    }}
                  >
                    <Play className="h-4 w-4" />
                    <span>启动服务</span>
                  </button>
                )}
              </div>
            </div>
          </div>
        )}
      </NativePushLayer>
    </div>
  );
}

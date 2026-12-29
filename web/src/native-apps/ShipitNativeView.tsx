import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Preloader } from '../components/ui/Spinner';
import {
  Copy,
  KeyRound,
  RefreshCw,
  Rocket,
  RotateCcw,
  XCircle
} from 'lucide-react';
import { toast } from 'sonner';
import { copyText } from '../lib/api';
import { triggerHaptic } from '../lib/haptics';
import { useOverlayActions } from '../lib/store';
import { GlassSheet } from '../components/ui/GlassSheet';
import { SelectMenu } from '../components/ui/SelectMenu';
import { GlassIconTile } from '../components/service/ServiceAvatar';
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

interface ShipitApp {
  id: number;
  name: string;
  namespace: string;
  deployment: string;
  target?: { cluster: string; env: string };
  live?: { version?: string; desired?: number; ready?: number; converged?: boolean };
  deployed?: { image_version?: string; publish_message?: string; publish_time?: string };
  builds?: { commit?: string; image_version?: string; branch?: string; status?: string; commit_msg?: string }[];
  activeJobId?: string | null;
  activeJobState?: string | null;
  error?: string;
}

interface ShipitJob {
  id: string;
  appName?: string;
  state: string;
  branch?: string;
  commit?: { sha?: string };
  build?: { version?: string };
  createdAt?: number;
  error?: string;
  events?: { ts: number; message: string }[];
}

interface TokenStatus {
  ok: boolean;
  expiresInHours?: number;
  expiresAt?: string;
  error?: string;
  statusCode?: number;
}

interface BuildItem {
  commitShort: string;
  branch?: string;
  versionType?: string;
  status: string;
  published?: boolean;
  isCurrent?: boolean;
  commitMsg?: string;
  triggerMember?: string;
  createdAt?: string;
}

interface ReleaseItem {
  imageVersion: string;
  isCurrent?: boolean;
  publishMessage?: string;
  publisher?: string;
  triggerMember?: string;
  publishTime?: string;
  createdAt?: string;
}

const PHASES = ['queued', 'building', 'applying', 'publishing', 'verifying', 'succeeded'];
const PHASE_CN: Record<string, string> = {
  queued: '排队中',
  building: '构建中',
  applying: '发布申请',
  publishing: '发布升级',
  verifying: '等待收敛',
  succeeded: '成功',
  failed: '失败',
  cancelled: '已取消',
  superseded: '被顶替',
  interrupted: '已中断'
};
const TERMINAL = new Set(['succeeded', 'failed', 'cancelled', 'superseded', 'interrupted']);
const BUILTIN_TEMPLATES = [
  '修复线上问题，发布测试环境验证',
  '联调需要，发布测试环境',
  '回归验证，确认无副作用',
  '配置/文案调整，发布测试环境'
];

function appBadge(name: string): string {
  const parts = (name || 'A').split('-').filter(Boolean);
  if (parts.length === 1) return parts[0].slice(0, 2).toUpperCase();
  return (parts[0][0] + parts[parts.length - 1][0]).toUpperCase();
}

function phasePct(state: string): number {
  const idx = PHASES.indexOf(state);
  return idx < 0 ? 100 : Math.round((idx / (PHASES.length - 1)) * 100);
}

export function ShipitNativeView({
  basePath,
  active,
  reloadTick,
  backSignal,
  onNavChange
}: NativeModuleProps) {
  const { confirm } = useOverlayActions();
  const [apps, setApps] = useState<ShipitApp[]>([]);
  const [jobs, setJobs] = useState<ShipitJob[]>([]);
  const [tokenInfo, setTokenInfo] = useState<TokenStatus | null>(null);
  const [loading, setLoading] = useState(true);
  const [live, setLive] = useState(true);
  const [selectedAppName, setSelectedAppName] = useState<string | null>(null);
  const [historyTab, setHistoryTab] = useState<'builds' | 'releases'>('builds');
  const [builds, setBuilds] = useState<BuildItem[]>([]);
  const [releases, setReleases] = useState<ReleaseItem[]>([]);
  const [historyLoading, setHistoryLoading] = useState(false);

  // Publish Vaul Sheet state
  const [publishApp, setPublishApp] = useState<string | null>(null);
  const [branches, setBranches] = useState<string[]>(['master']);
  const [branch, setBranch] = useState('master');
  const [commits, setCommits] = useState<{ short: string; message: string }[]>([]);
  const [commitSha, setCommitSha] = useState('');
  const [reason, setReason] = useState('');
  const [submitting, setSubmitting] = useState(false);

  const lastBackRef = useRef(backSignal);

  const apiJson = useCallback(
    async <T,>(rel: string, init?: RequestInit): Promise<T> => {
      const res = await fetch(`${basePath}/${rel}`, init);
      const body = await res.json().catch(() => ({}));
      if (!res.ok) {
        const err: any = new Error(body.error || body.detail || res.statusText || `HTTP ${res.status}`);
        err.status = res.status;
        throw err;
      }
      return body as T;
    },
    [basePath]
  );

  const loadAll = useCallback(async () => {
    try {
      const [appsRes, jobsRes] = await Promise.all([
        apiJson<{ apps?: ShipitApp[] }>('api/apps'),
        apiJson<{ jobs?: ShipitJob[] }>('api/jobs?active=1')
      ]);
      setApps(appsRes.apps || []);
      setJobs(jobsRes.jobs || []);
    } catch (e: any) {
      toast.error(`读取应用失败：${e.message}`);
    } finally {
      setLoading(false);
    }

    try {
      const t = await apiJson<{ expiresInHours: number; expiresAt: string }>('api/token/status');
      setTokenInfo({ ok: true, expiresInHours: t.expiresInHours, expiresAt: t.expiresAt });
    } catch (e: any) {
      setTokenInfo({ ok: false, error: e.message, statusCode: e.status });
    }
  }, [apiJson]);

  useEffect(() => {
    if (!active) return;
    void loadAll();
    const es = new EventSource(`${basePath}/api/stream`);
    es.onopen = () => setLive(true);
    es.onerror = () => setLive(false);
    es.addEventListener('job', (ev: MessageEvent) => {
      try {
        const j: ShipitJob = JSON.parse(ev.data);
        if (j.state === 'succeeded') {
          triggerHaptic('success');
          toast.success(`${j.appName || ''} 发布成功`);
        } else if (j.state === 'failed') {
          triggerHaptic('error');
          toast.error(`发布失败：${j.error || ''}`);
        }
        void loadAll();
      } catch {
        // ignore
      }
    });
    return () => es.close();
  }, [active, basePath, loadAll]);

  useEffect(() => {
    if (reloadTick > 0) void loadAll();
  }, [reloadTick, loadAll]);

  useEffect(() => {
    if (backSignal !== lastBackRef.current) {
      lastBackRef.current = backSignal;
      if (selectedAppName) setSelectedAppName(null);
    }
  }, [backSignal, selectedAppName]);

  const clusterGroups = useMemo(() => {
    const byCluster = new Map<string, { cluster: string; env: string; isProd: boolean; apps: ShipitApp[] }>();
    for (const a of apps) {
      const cluster = (a.target?.cluster || 'default').trim();
      const env = (a.target?.env || '').trim();
      const isProd = /prod|prd|online|live/i.test(env) || (!/test|dev|stag|qa/i.test(cluster) && Boolean(a.target?.cluster) && /prod|meta/i.test(cluster));
      const existing = byCluster.get(cluster);
      if (existing) {
        existing.apps.push(a);
      } else {
        byCluster.set(cluster, { cluster, env, isProd, apps: [a] });
      }
    }
    return Array.from(byCluster.values()).sort((a, b) => Number(a.isProd) - Number(b.isProd));
  }, [apps]);

  const clusterSummary = useMemo(() => {
    if (clusterGroups.length === 0) return '发布台';
    return clusterGroups.map((g) => g.cluster).join(' / ');
  }, [clusterGroups]);

  useEffect(() => {
    if (selectedAppName) {
      onNavChange({ subTitle: selectedAppName, canBack: true, backLabel: '应用清单' });
    } else {
      onNavChange({ subTitle: clusterSummary, canBack: false });
    }
  }, [selectedAppName, clusterSummary, onNavChange]);

  // Load build/release history when opening detail
  useEffect(() => {
    if (!selectedAppName) return;
    let cancelled = false;
    setHistoryLoading(true);
    (async () => {
      try {
        if (historyTab === 'builds') {
          const res = await apiJson<{ builds?: BuildItem[] }>(
            `api/apps/${encodeURIComponent(selectedAppName)}/builds?limit=25`
          );
          if (!cancelled) setBuilds(res.builds || []);
        } else {
          const res = await apiJson<{ releases?: ReleaseItem[] }>(
            `api/apps/${encodeURIComponent(selectedAppName)}/releases?limit=30`
          );
          if (!cancelled) setReleases(res.releases || []);
        }
      } catch (e: any) {
        if (!cancelled) toast.error(`加载历史失败：${e.message}`);
      } finally {
        if (!cancelled) setHistoryLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [apiJson, selectedAppName, historyTab]);

  // Publish Sheet helpers
  const loadCommits = useCallback(
    async (app: string, br: string) => {
      try {
        const res = await apiJson<{ commits?: { short: string; message: string }[] }>(
          `api/apps/${encodeURIComponent(app)}/commits?branch=${encodeURIComponent(br)}&limit=20`
        );
        setCommits(res.commits || []);
      } catch {
        setCommits([]);
      }
    },
    [apiJson]
  );

  const openPublishSheet = useCallback(
    async (app: string) => {
      triggerHaptic('light');
      setPublishApp(app);
      setReason('');
      setCommitSha('');
      setCommits([]);
      try {
        const b = await apiJson<{ defaultBranch: string; branches: string[] }>(
          `api/apps/${encodeURIComponent(app)}/branches`
        );
        const list = b.branches?.length ? b.branches : ['master'];
        const def = b.defaultBranch || list[0] || 'master';
        setBranches(list);
        setBranch(def);
        void loadCommits(app, def);
      } catch (e: any) {
        toast.error(`分支加载失败：${e.message}`);
      }
    },
    [apiJson, loadCommits]
  );

  const handleDeploy = async () => {
    if (!publishApp) return;
    const trimmed = reason.trim();
    if (!trimmed) {
      triggerHaptic('error');
      toast.error('请填写发布说明');
      return;
    }
    setSubmitting(true);
    try {
      const out = await apiJson<{ reused?: boolean; job: { id: string } }>('api/deploy', {
        method: 'POST',
        headers: { 'content-type': 'application/json' },
        body: JSON.stringify({
          app: publishApp,
          reason: trimmed,
          branch,
          sha: commitSha || undefined
        })
      });
      triggerHaptic('success');
      toast.success(out.reused ? '已复用进行中的相同发布任务' : `已发起发布 ${out.job.id.slice(0, 8)}`);
      setPublishApp(null);
      void loadAll();
    } catch (e: any) {
      triggerHaptic('error');
      toast.error(`发布失败：${e.message}`);
    } finally {
      setSubmitting(false);
    }
  };

  const handleRollback = async (app: string) => {
    const ok = await confirm({
      title: `回滚 ${app}`,
      message: `确认把 ${app} 回滚到上一个已发布版本吗？`,
      confirmLabel: '确认回滚',
      danger: true
    });
    if (!ok) return;
    try {
      const r = await apiJson<{ rolledBackTo: string }>(`api/apps/${encodeURIComponent(app)}/rollback`, {
        method: 'POST'
      });
      triggerHaptic('success');
      toast.success(`已回滚到 ${r.rolledBackTo}`);
      void loadAll();
    } catch (e: any) {
      triggerHaptic('error');
      toast.error(`回滚失败：${e.message}`);
    }
  };

  const handleCancelJob = async (jobId: string) => {
    try {
      await apiJson(`api/jobs/${encodeURIComponent(jobId)}/cancel`, { method: 'POST' });
      triggerHaptic('light');
      toast.success('已提交取消请求');
      void loadAll();
    } catch (e: any) {
      toast.error(`取消失败：${e.message}`);
    }
  };

  const handleRefreshToken = async (via: 'edge' | 'sso') => {
    toast.info(via === 'sso' ? '正在走 SSO 刷新…' : '正在复用 Edge 会话刷新凭据…');
    try {
      const r = await apiJson<{ detail?: string }>('api/token/refresh', {
        method: 'POST',
        headers: { 'content-type': 'application/json' },
        body: JSON.stringify({ via })
      });
      triggerHaptic('success');
      toast.success(r.detail || '凭据已刷新');
      void loadAll();
    } catch (e: any) {
      triggerHaptic('error');
      toast.error(`刷新失败：${e.message}`);
    }
  };

  const handleCopyToken = async () => {
    try {
      const r = await apiJson<{ authorization: string }>('api/token');
      await copyText(r.authorization, 'Token 已复制');
    } catch (e: any) {
      toast.error(`复制失败：${e.message}`);
    }
  };

  const selectedApp = useMemo(
    () => (selectedAppName ? apps.find((a) => a.name === selectedAppName) || null : null),
    [selectedAppName, apps]
  );

  const renderGroup = (list: ShipitApp[], header: string, isProd: boolean) => (
    <InsetGroup
      header={header}
      headerRight={isProd ? '谨慎操作 · 核对 commit' : `${list.length} 个应用 · 左滑快操作`}
    >
      {list.map((a) => {
        const liveVer = a.live?.version || a.deployed?.image_version || '—';
        const converged = a.live?.converged;
        const swipeActions: SwipeAction[] = [
          {
            key: 'publish',
            label: '发布',
            tone: 'primary',
            icon: <Rocket className="h-4 w-4" />,
            onAction: () => void openPublishSheet(a.name)
          },
          {
            key: 'rollback',
            label: '回滚',
            tone: 'warn',
            icon: <RotateCcw className="h-4 w-4" />,
            onAction: () => void handleRollback(a.name)
          }
        ];

        return (
          <SwipeActionRow
            key={a.name}
            actions={swipeActions}
            onPress={() => {
              triggerHaptic('selection');
              setHistoryTab('builds');
              setSelectedAppName(a.name);
            }}
          >
            <InsetRow
              lead={
                <GlassIconTile
                  label={appBadge(a.name)}
                  tone={isProd ? 'amber' : 'sapphire'}
                  variant="jewel"
                  size="md"
                />
              }
              title={a.name}
              badge={
                a.activeJobId ? (
                  <span className="shrink-0 rounded-full bg-blue-500/[0.12] px-2 py-0.5 text-xs font-semibold text-blue-600">
                    {PHASE_CN[a.activeJobState || ''] || '进行中'}
                  </span>
                ) : null
              }
              subtitle={
                <span className="font-mono text-xs tabular">
                  {liveVer}
                </span>
              }
              after={
                a.live ? (
                  <span
                    className={`inline-flex items-center gap-1.5 rounded-full px-2 py-0.5 font-mono text-xs font-semibold tabular ${
                      converged
                        ? 'bg-emerald-500/[0.10] text-emerald-700'
                        : 'bg-amber-500/[0.12] text-amber-700'
                    }`}
                  >
                    <span className={`h-1.5 w-1.5 rounded-full ${converged ? 'bg-emerald-500' : 'bg-amber-500'}`} />
                    {a.live.ready ?? 0}/{a.live.desired ?? 0}
                  </span>
                ) : (
                  <span className="rounded-full bg-slate-500/[0.08] px-2 py-0.5 text-xs text-[var(--t-text-muted)]">
                    未知
                  </span>
                )
              }
            />
          </SwipeActionRow>
        );
      })}
    </InsetGroup>
  );

  return (
    <div className="relative flex min-h-0 flex-1 flex-col overflow-hidden bg-[var(--t-bg-canvas)]">
      {/* Level 1: Credentials + Active Jobs + App Groups */}
      <PullToRefresh onRefresh={loadAll}>
        <div className="mx-auto w-full max-w-[var(--size-container-max)] px-4 pt-3 pb-8 lg:px-6 lg:pt-5">
          {/* Compact Credential Strip */}
          <div className="kw-surface mb-4 rounded-[var(--radius-md)] p-4">
            <div className="flex flex-wrap items-center justify-between gap-2.5">
              <div className="flex items-center gap-2">
                <KeyRound className="h-4 w-4 text-[var(--t-text-muted)]" />
                {tokenInfo?.ok ? (
                  <span className="inline-flex items-center gap-1.5 rounded-full bg-emerald-500/[0.11] px-2.5 py-0.5 text-xs font-semibold text-emerald-700">
                    <span className="h-1.5 w-1.5 rounded-full bg-emerald-500" />
                    凭据有效 · 剩 {tokenInfo.expiresInHours}h
                  </span>
                ) : (
                  <span className="inline-flex items-center gap-1.5 rounded-full bg-amber-500/[0.14] px-2.5 py-0.5 text-xs font-semibold text-amber-700">
                    <span className="h-1.5 w-1.5 rounded-full bg-amber-500" />
                    {tokenInfo ? '凭据需刷新' : '检查凭据中…'}
                  </span>
                )}
                <span
                  className={`inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-xs font-medium ${
                    live ? 'bg-[var(--t-bg-subtle)] text-[var(--t-text-secondary)]' : 'bg-amber-500/[0.14] text-amber-700'
                  }`}
                >
                  {live ? 'SSE 实时' : '重连中'}
                </span>
              </div>
              <div className="flex items-center gap-1.5">
                <button
                  type="button"
                  onClick={() => void handleRefreshToken('edge')}
                  className="kw-btn-sec h-8 px-3 kw-text-meta"
                >
                  <RefreshCw className="h-3 w-3" />
                  <span>刷新凭据</span>
                </button>
                <button
                  type="button"
                  onClick={() => void handleCopyToken()}
                  className="kw-btn-sec h-8 px-3 kw-text-meta"
                >
                  <Copy className="h-3 w-3" />
                  <span>Token</span>
                </button>
              </div>
            </div>
          </div>

          {/* Active Jobs */}
          {jobs.length > 0 && (
            <div className="mb-4 space-y-2.5">
              {jobs.map((j) => (
                <div
                  key={j.id}
                  className="kw-surface rounded-[var(--radius-md)] border border-blue-500/20 p-4"
                >
                  <div className="flex items-center justify-between gap-2">
                    <div className="flex min-w-0 items-center gap-2">
                      <span className="truncate text-sm font-semibold">{j.appName}</span>
                      <span className="rounded-full bg-blue-500/[0.11] px-2 py-0.5 font-mono text-xs font-semibold text-blue-600">
                        {PHASE_CN[j.state] || j.state}
                      </span>
                    </div>
                    {!TERMINAL.has(j.state) && (
                      <button
                        type="button"
                        onClick={() => void handleCancelJob(j.id)}
                        className="kw-btn-danger h-8 px-3 text-xs"
                      >
                        <XCircle className="h-3.5 w-3.5" />
                        <span>取消</span>
                      </button>
                    )}
                  </div>
                  <div className="mt-2.5 h-2 overflow-hidden rounded-full bg-[var(--t-bg-subtle)]">
                    <div
                      className="h-full rounded-full bg-[var(--t-accent)] kw-progress-bar duration-300"
                      style={{ width: `${phasePct(j.state)}%` }}
                    />
                  </div>
                  {j.events && j.events.length > 0 && (
                    <div className="mt-2 truncate font-mono text-xs text-[var(--t-text-muted)]">
                      {j.events[j.events.length - 1].message}
                    </div>
                  )}
                </div>
              ))}
            </div>
          )}

          {loading ? (
            <div className="flex items-center justify-center gap-2 py-12 text-sm text-[var(--t-text-muted)]">
              <Preloader className="h-4 w-4" />
              <span>读取发布应用…</span>
            </div>
          ) : (
            <>
              {clusterGroups.map((g) => (
                <div key={g.cluster}>
                  {renderGroup(
                    g.apps,
                    `${g.isProd ? '生产集群' : '测试环境'} · ${g.cluster}`,
                    g.isProd
                  )}
                </div>
              ))}
            </>
          )}
        </div>
      </PullToRefresh>

      {/* Level 2: Pushed App Detail & Build/Release History */}
      <NativePushLayer
        open={Boolean(selectedAppName)}
        onBack={() => setSelectedAppName(null)}
        layerKey={`shipit-detail-${selectedAppName || 'none'}`}
      >
        {selectedApp && (
          <div className="relative flex min-h-0 flex-1 flex-col bg-[var(--t-bg-canvas)]">
            <div className="kw-native-scroll min-h-0 flex-1 overflow-y-auto px-4 pt-4 pb-[var(--kw-safe-dock-pb)]">
              <div className="mx-auto max-w-[var(--size-container-max)] space-y-4">
                {/* Live Version Summary */}
                <div className="kw-surface rounded-[var(--radius-md)] p-4">
                  <div className="flex items-center justify-between gap-2">
                    <span className="kw-text-meta font-semibold text-[var(--t-text-muted)]">当前线上版本</span>
                    <span className="font-mono text-xs text-[var(--t-text-muted)]">
                      #{selectedApp.id} · {selectedApp.namespace}/{selectedApp.deployment}
                    </span>
                  </div>
                  <div className="mt-1.5 font-mono text-lg font-bold text-[var(--t-text-primary)] tabular">
                    {selectedApp.live?.version || selectedApp.deployed?.image_version || '—'}
                  </div>
                  {selectedApp.deployed?.publish_message && (
                    <p className="mt-2 kw-text-meta text-[var(--t-text-secondary)]">
                      {selectedApp.deployed.publish_message}
                    </p>
                  )}
                </div>

                {/* History Segmented Tabs */}
                <div className="flex items-center justify-between">
                  <SpringSegmented<'builds' | 'releases'>
                    layoutId={`shipit-hist-${selectedApp.name}`}
                    value={historyTab}
                    onChange={setHistoryTab}
                    ariaLabel="历史类型"
                    options={[
                      { value: 'builds', label: '构建记录' },
                      { value: 'releases', label: '发布记录' }
                    ]}
                  />
                </div>

                {historyLoading ? (
                  <div className="flex items-center justify-center gap-2 py-10 kw-text-meta text-[var(--t-text-muted)]">
                    <Preloader className="h-4 w-4" />
                    <span>加载历史记录…</span>
                  </div>
                ) : historyTab === 'builds' ? (
                  builds.length === 0 ? (
                    <div className="kw-surface rounded-[var(--radius-md)] py-8 text-center kw-text-meta text-[var(--t-text-muted)]">
                      暂无构建记录
                    </div>
                  ) : (
                    <InsetGroup>
                      {builds.map((b, i) => (
                        <InsetRow
                          key={`${b.commitShort}-${i}`}
                          chevron={false}
                          title={
                            <span className="font-mono text-sm">
                              {b.commitShort}
                              {b.isCurrent ? ' ★' : ''}
                            </span>
                          }
                          badge={
                            <>
                              <span
                                className={`rounded-[var(--radius-xs)] px-1.5 py-0.5 text-xs font-medium ${
                                  b.status === 'success'
                                    ? 'bg-[var(--t-ok-soft)] text-[var(--t-ok)]'
                                    : b.status === 'failure'
                                      ? 'bg-[var(--t-danger-soft)] text-[var(--t-danger)]'
                                      : 'bg-[var(--t-accent-soft)] text-[var(--t-accent)]'
                                }`}
                              >
                                {b.status}
                              </span>
                              {b.published && (
                                <span className="rounded-[var(--radius-xs)] bg-[var(--t-bg-subtle)] px-1.5 py-0.5 text-xs text-[var(--t-text-secondary)]">
                                  已发布
                                </span>
                              )}
                            </>
                          }
                          subtitle={b.commitMsg || `${b.branch || '—'} · ${b.triggerMember || '—'}`}
                          after={
                            <span className="font-mono text-xs text-[var(--t-text-muted)]">
                              {(b.createdAt || '').slice(5, 16)}
                            </span>
                          }
                        />
                      ))}
                    </InsetGroup>
                  )
                ) : releases.length === 0 ? (
                  <div className="kw-surface rounded-[var(--radius-md)] py-8 text-center kw-text-meta text-[var(--t-text-muted)]">
                    暂无发布记录
                  </div>
                ) : (
                  <InsetGroup>
                    {releases.map((r, i) => (
                      <InsetRow
                        key={`${r.imageVersion}-${i}`}
                        chevron={false}
                        title={
                          <span className="font-mono text-sm">
                            {r.imageVersion}
                            {r.isCurrent ? ' ★' : ''}
                          </span>
                        }
                        subtitle={r.publishMessage || '—'}
                        after={
                          <div className="flex flex-col items-end">
                            <span className="text-xs text-[var(--t-text-secondary)]">
                              {r.publisher || r.triggerMember || '—'}
                            </span>
                            <span className="font-mono text-xs text-[var(--t-text-muted)]">
                              {(r.publishTime || r.createdAt || '').slice(5, 16)}
                            </span>
                          </div>
                        }
                      />
                    ))}
                  </InsetGroup>
                )}
              </div>
            </div>

            {/* Floating Liquid Glass Bottom Action Pill Dock */}
            <div
              className="pointer-events-none fixed inset-x-0 bottom-0 z-40 flex justify-center px-4"
              style={{ paddingBottom: 'max(10px, calc(env(safe-area-inset-bottom, 0px) - 6px))' }}
            >
              <div className="kw-liquid-glass pointer-events-auto flex w-full max-w-[var(--kw-modal-w-sm)] items-center gap-2 rounded-full p-1.5">
                <button
                  type="button"
                  onClick={() => void openPublishSheet(selectedApp.name)}
                  className="flex h-11 flex-1 items-center justify-center gap-1.5 rounded-full text-sm font-semibold text-white transition-transform active:scale-97"
                  style={{
                    background: 'linear-gradient(180deg, #2b303b 0%, #111318 100%)',
                    boxShadow: '0 4px 12px rgba(17, 19, 24, 0.22), inset 0 1px 0.5px rgba(255, 255, 255, 0.25)'
                  }}
                >
                  <Rocket className="h-4 w-4" />
                  <span>发布 {selectedApp.name}</span>
                </button>
                <button
                  type="button"
                  onClick={() => void handleRollback(selectedApp.name)}
                  className="kw-liquid-glass-pill flex h-11 items-center justify-center gap-1.5 rounded-full px-5 text-sm font-semibold text-[var(--t-text-primary)] transition-transform active:scale-95"
                >
                  <RotateCcw className="h-4 w-4" />
                  <span>回滚</span>
                </button>
              </div>
            </div>
          </div>
        )}
      </NativePushLayer>

      {/* Vaul Bottom Sheet: Publish Form */}
      <GlassSheet
        open={Boolean(publishApp)}
        onOpenChange={(v) => {
          if (!v) setPublishApp(null);
        }}
        title={publishApp ? `发布 ${publishApp}` : '发布'}
        subtitle="选择目标分支与版本说明"
        footer={
          <div className="flex items-center justify-end gap-2">
            <button
              type="button"
              onClick={() => setPublishApp(null)}
              className="kw-btn-sec h-9 px-4 text-sm"
            >
              取消
            </button>
            <button
              type="button"
              disabled={submitting}
              onClick={() => void handleDeploy()}
              className="kw-btn-primary h-9 px-5 text-sm"
            >
              {submitting ? '提交中…' : '确认发布'}
            </button>
          </div>
        }
      >
        <div className="space-y-4">
          <div className="space-y-1.5">
            <span className="block kw-text-meta font-medium text-[var(--t-text-primary)]">
              目标分支
            </span>
            <SelectMenu
              ariaLabel="目标分支"
              size="md"
              fullWidth
              value={branch}
              onChange={(next) => {
                setBranch(next);
                setCommitSha('');
                if (publishApp) void loadCommits(publishApp, next);
              }}
              options={branches.map((b) => ({ value: b, label: b }))}
            />
          </div>

          <div className="space-y-1.5">
            <span className="block kw-text-meta font-medium text-[var(--t-text-primary)]">
              指定 Commit（默认最新）
            </span>
            <SelectMenu
              ariaLabel="指定 Commit"
              size="md"
              fullWidth
              value={commitSha}
              onChange={setCommitSha}
              options={[
                { value: '', label: '该分支最新提交' },
                ...commits.map((c) => ({
                  value: c.short,
                  label: `${c.short} · ${(c.message || '').slice(0, 48)}`
                }))
              ]}
            />
          </div>

          <div className="space-y-1.5">
            <label htmlFor="shipit-reason" className="kw-text-meta font-medium text-[var(--t-text-primary)]">
              版本说明 <span className="text-[var(--t-danger)]">*</span>
            </label>
            <textarea
              id="shipit-reason"
              value={reason}
              onChange={(e) => setReason(e.target.value)}
              rows={3}
              placeholder="例如：修复会员支付回跳，验证微信 H5"
              className="kw-input h-auto py-2.5"
            />
            <div className="flex flex-wrap gap-1.5 pt-1">
              {BUILTIN_TEMPLATES.map((tpl) => (
                <button
                  key={tpl}
                  type="button"
                  onClick={() => {
                    triggerHaptic('selection');
                    setReason(tpl);
                  }}
                  className="rounded-[var(--radius-sm)] border border-[var(--t-border-subtle)] bg-[var(--t-bg-subtle)] px-2.5 py-1 text-xs text-[var(--t-text-secondary)] active:bg-[var(--t-bg-hover)]"
                >
                  {tpl}
                </button>
              ))}
            </div>
          </div>
        </div>
      </GlassSheet>
    </div>
  );
}

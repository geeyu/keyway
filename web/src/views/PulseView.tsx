import { useEffect, useMemo, useState } from 'react';
import {
  Activity,
  ArrowUpDown,
  Gauge,
  Globe,
  Lock,
  RefreshCw,
  ScrollText,
  Shield,
  Wifi,
  Zap,
  type LucideIcon
} from 'lucide-react';
import { GlassIconTile, ServiceAvatar } from '../components/ServiceAvatar';
import { Sparkline } from '../components/Sparkline';
import { boot, fmtBytes, fmtDuration, fmtNum, serviceAccessMode } from '../lib/api';
import { accessModeMeta, type GlassTone } from '../lib/icons';
import { useKeyway } from '../lib/store';
import type { AccessMode } from '../lib/types';

const PERM_GLYPH: Record<AccessMode, typeof Lock> = {
  private: Lock,
  lan: Wifi,
  lan_only: Shield,
  public: Globe
};

export function PulseView() {
  const { services, health, stats, sseConnected, refreshStats, setDetailSvc, setTab } = useKeyway();
  const [refreshing, setRefreshing] = useState(false);

  useEffect(() => {
    void refreshStats(true);
    const id = window.setInterval(() => {
      if (!document.hidden) void refreshStats(true);
    }, 10000);
    return () => clearInterval(id);
  }, [refreshStats]);

  const handleRefresh = async () => {
    setRefreshing(true);
    await refreshStats(false);
    setRefreshing(false);
  };

  const totalSvcs = services.length;
  const upSvcs = services.filter((s) => health[s.id]?.status === 'up').length;
  const downSvcs = services.filter((s) => health[s.id]?.status === 'down').length;

  const req = Number(stats.requests) || 0;
  const errs = Number(stats.errors) || 0;
  const errPct = req > 0 ? `${((errs / req) * 100).toFixed(1)}%` : '0.0%';

  const serviceRows = useMemo(() => {
    const byID = new Map((stats.services || []).map((s) => [s.id, s]));
    return services
      .map((svc) => {
        const st = byID.get(svc.id);
        return {
          svc,
          requests: st?.requests || 0,
          errors: st?.errors || 0,
          avg_ms: st?.avg_ms || 0,
          bytes_out: st?.bytes_out || 0,
          bytes_in: st?.bytes_in || 0
        };
      })
      .sort((a, b) => b.requests - a.requests);
  }, [services, stats.services]);

  return (
    <div className="mx-auto w-full max-w-[var(--size-container-max)] space-y-6">
      {/* Desktop Header */}
      <section className="kw-surface hidden flex-wrap items-center justify-between gap-3 rounded-[var(--radius-lg)] px-5 py-4 lg:flex">
        <div>
          <div className="flex flex-wrap items-center gap-2.5">
            <h1 className="text-xl font-semibold tracking-tight text-[var(--color-text-primary)]">
              动态
            </h1>
            <span
              className={`inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-xs font-medium ${
                totalSvcs === 0
                  ? 'bg-[var(--color-bg-subtle)] text-[var(--color-text-secondary)]'
                  : downSvcs === 0
                    ? 'bg-[var(--color-accent-ok-soft)] text-[var(--color-accent-ok)]'
                    : 'bg-[var(--color-accent-warn-soft)] text-[var(--color-accent-warn)]'
              }`}
            >
              <span className="h-1.5 w-1.5 rounded-full bg-current" />
              {totalSvcs === 0 ? '网关就绪' : downSvcs === 0 ? '运行平稳' : `${downSvcs} 项异常`}
            </span>
          </div>
          <p className="mt-1 font-mono text-xs text-[var(--color-text-muted)] tabular">
            {boot.version} · 持续运行 {fmtDuration(stats.uptime_seconds)}
          </p>
        </div>

        <div className="flex items-center gap-2">
          <span
            className={`hidden items-center gap-1.5 rounded-full border border-[var(--color-border-subtle)] bg-[var(--color-bg-surface)] px-3 py-1 text-xs font-medium shadow-[var(--shadow-sm)] sm:inline-flex ${
              sseConnected ? 'text-[var(--color-accent-ok)]' : 'text-[var(--color-text-muted)]'
            }`}
          >
            <span className={`h-1.5 w-1.5 rounded-full ${sseConnected ? 'bg-emerald-600' : 'bg-slate-400'}`} />
            {sseConnected ? 'SSE 实时同步' : '已断开'}
          </span>
          <button
            type="button"
            onClick={() => setTab('logs')}
            className="kw-btn-sec h-9 rounded-full px-4 text-sm"
          >
            <ScrollText className="h-3.5 w-3.5" />
            <span>安全日志</span>
          </button>
          <button
            type="button"
            disabled={refreshing}
            onClick={() => void handleRefresh()}
            className="kw-btn-sec h-9 rounded-full px-4 text-sm"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${refreshing ? 'animate-spin' : ''}`} />
            <span>刷新</span>
          </button>
        </div>
      </section>

      {/* KPI Metric Cards */}
      <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
        <MetricCell
          icon={Activity}
          iconTone={downSvcs > 0 ? 'amber' : 'emerald'}
          label="服务在线"
          value={`${upSvcs}/${totalSvcs}`}
          sub={downSvcs > 0 ? `${downSvcs} 项离线` : '全部连通'}
          tone={downSvcs > 0 ? 'warn' : 'ok'}
        />
        <MetricCell
          icon={Zap}
          iconTone="sapphire"
          label="累计请求"
          value={fmtNum(req)}
          sub={`在途 ${fmtNum(stats.active_requests || 0)} HTTP / ${fmtNum(stats.active_ws || 0)} WS`}
        />
        <MetricCell
          icon={Gauge}
          iconTone={errs > 0 ? 'amber' : 'indigo'}
          label="平均耗时"
          value={stats.avg_ms ? `${Number(stats.avg_ms).toFixed(1)}ms` : '—'}
          sub={`错误率 ${errPct}`}
          tone={errs > 0 ? 'warn' : undefined}
        />
        <MetricCell
          icon={ArrowUpDown}
          iconTone="teal"
          label="出站流量"
          value={fmtBytes(stats.bytes_out)}
          sub={`入站 ${fmtBytes(stats.bytes_in)}`}
        />
      </div>

      {/* Per-service Health List */}
      <section className="space-y-2.5">
        <div className="flex flex-wrap items-center justify-between gap-2 px-0.5">
          <h2 className="text-sm font-semibold text-[var(--color-text-secondary)]">分服务健康脉搏</h2>
          <span className="text-xs text-[var(--color-text-muted)]">点击查看路由与探活详情</span>
        </div>

        {serviceRows.length === 0 ? (
          <div className="kw-surface rounded-[var(--radius-lg)] px-6 py-10 text-center">
            <p className="text-sm font-semibold text-[var(--color-text-primary)]">尚未接入任何被代理服务</p>
            <p className="mt-1 text-[var(--font-size-meta)] text-[var(--color-text-secondary)]">
              前往应用列表添加服务后，这里将持续展示延迟曲线与流量统计。
            </p>
            <button
              type="button"
              onClick={() => setTab('apps')}
              className="kw-btn-primary mt-4 h-9 px-4 text-sm"
            >
              前往应用
            </button>
          </div>
        ) : (
          <div className="kw-ios-group overflow-hidden rounded-[var(--radius-lg)]">
            {serviceRows.map((row) => {
              const h = health[row.svc.id];
              const isUp = h?.status === 'up';
              const isDown = h?.status === 'down';
              const mode = serviceAccessMode(row.svc);
              const meta = accessModeMeta(mode);
              const PermIcon = PERM_GLYPH[mode];
              return (
                <button
                  key={row.svc.id}
                  type="button"
                  onClick={() => setDetailSvc(row.svc)}
                  className="flex min-h-16 w-full cursor-pointer items-center gap-3.5 px-4 py-3 text-left transition-colors active:bg-[var(--color-bg-hover)] md:hover:bg-[var(--color-bg-canvas)]"
                >
                  <ServiceAvatar svc={row.svc} size="sm" />
                  <div className="min-w-0 flex-1">
                    {/* Row 1 (mobile & desktop): Full service name + desktop inline meta + right latency pill */}
                    <div className="flex items-center justify-between gap-2">
                      <div className="flex min-w-0 items-center gap-1.5">
                        <span className="truncate text-sm font-semibold tracking-tight text-[var(--color-text-primary)]">
                          {row.svc.name}
                        </span>
                        <span
                          className={`hidden h-5 shrink-0 items-center gap-0.5 rounded-full px-2 text-xs font-medium leading-none sm:inline-flex ${meta.toneClass}`}
                        >
                          <PermIcon className="h-2.5 w-2.5 shrink-0" strokeWidth={2.2} />
                          <span>{meta.shortLabel}</span>
                        </span>
                        <span className="hidden font-mono text-xs text-[var(--color-text-muted)] sm:inline">
                          /p{row.svc.path}/
                        </span>
                      </div>

                      <div className="flex shrink-0 items-center gap-2.5">
                        <span className="hidden sm:inline-flex">
                          <Sparkline history={h?.history} />
                        </span>
                        <span
                          className={`inline-flex min-w-14 items-center justify-center rounded-full px-2.5 py-0.5 font-mono text-xs font-semibold tabular ${
                            isUp
                              ? 'bg-[var(--color-accent-ok-soft)] text-[var(--color-accent-ok)]'
                              : isDown
                                ? 'bg-[var(--color-accent-danger-soft)] text-[var(--color-accent-danger)]'
                                : 'bg-[var(--color-bg-subtle)] text-[var(--color-text-muted)]'
                          }`}
                        >
                          {isUp ? ((h?.latency_ms ?? 0) < 1 ? '<1ms' : `${h?.latency_ms}ms`) : isDown ? '离线' : '—'}
                        </span>
                      </div>
                    </div>

                    {/* Row 2: Mobile shows access badge + metrics + sparkline cleanly; desktop shows metrics */}
                    <div className="mt-1 flex items-center justify-between gap-2">
                      <div className="flex min-w-0 items-center gap-1.5">
                        <span
                          className={`inline-flex h-5 shrink-0 items-center gap-0.5 rounded-full px-2 text-xs font-medium leading-none sm:hidden ${meta.toneClass}`}
                        >
                          <PermIcon className="h-2.5 w-2.5 shrink-0" strokeWidth={2.2} />
                          <span>{meta.shortLabel}</span>
                        </span>
                        <span className="truncate font-mono text-xs text-[var(--color-text-muted)] tabular">
                          {fmtNum(row.requests)} 请求 · {fmtBytes(row.bytes_out)}
                        </span>
                      </div>
                      <span className="shrink-0 sm:hidden">
                        <Sparkline history={h?.history} />
                      </span>
                    </div>
                  </div>
                </button>
              );
            })}
          </div>
        )}
      </section>
    </div>
  );
}

function MetricCell({
  icon,
  iconTone,
  label,
  value,
  sub,
  tone
}: {
  icon: LucideIcon;
  iconTone: GlassTone;
  label: string;
  value: string;
  sub?: string;
  tone?: 'ok' | 'warn';
}) {
  return (
    <div className="kw-surface rounded-[var(--radius-lg)] px-4 py-3.5">
      <div className="flex items-center justify-between gap-2">
        <span className="text-[var(--font-size-meta)] font-medium text-[var(--color-text-muted)]">{label}</span>
        <GlassIconTile icon={icon} tone={iconTone} variant="frosted" size="xs" />
      </div>
      <div
        className={`mt-2 truncate font-mono text-xl font-semibold tracking-tight tabular ${
          tone === 'warn'
            ? 'text-[var(--color-accent-warn)]'
            : tone === 'ok'
              ? 'text-[var(--color-accent-ok)]'
              : 'text-[var(--color-text-primary)]'
        }`}
      >
        {value}
      </div>
      {sub && (
        <div className="mt-1 truncate font-mono text-xs text-[var(--color-text-muted)] tabular">{sub}</div>
      )}
    </div>
  );
}

import { accessModeMeta } from '../../lib/icons';
import type { AccessMode, HealthState } from '../../lib/types';

export function formatLatency(ms?: number): string {
  if (ms === undefined || ms === null) return '';
  return ms < 1 ? '<1ms' : `${ms}ms`;
}

export function AccessModeBadge({
  mode,
  variant = 'short',
  size = 'sm',
  className = ''
}: {
  mode: AccessMode;
  variant?: 'short' | 'full';
  size?: 'xs' | 'sm';
  className?: string;
}) {
  const meta = accessModeMeta(mode);
  const Icon = meta.Icon;
  const text = variant === 'full' ? meta.label : meta.shortLabel;
  const sz =
    size === 'xs'
      ? 'h-5 gap-0.5 px-1.5 text-xs'
      : 'h-6 gap-1 px-2 text-xs';
  const iconSz = size === 'xs' ? 'h-2.5 w-2.5' : 'h-3 w-3';

  return (
    <span
      className={`inline-flex shrink-0 items-center rounded-full font-semibold leading-none whitespace-nowrap ${sz} ${meta.toneClass} ${className}`}
      title={`${meta.label}：${meta.desc}`}
    >
      <Icon className={`${iconSz} shrink-0`} strokeWidth={2.2} />
      <span>{text}</span>
    </span>
  );
}

export function HealthStatusBadge({
  health,
  compact = false
}: {
  health?: HealthState;
  compact?: boolean;
}) {
  const status = health?.status;
  const lat = formatLatency(health?.latency_ms);
  const label =
    status === 'up'
      ? lat
        ? compact
          ? lat
          : `在线 · ${lat}`
        : '在线'
      : status === 'down'
        ? '离线'
        : '未探测';
  const tone =
    status === 'up'
      ? 'bg-emerald-500/15 text-emerald-700'
      : status === 'down'
        ? 'bg-red-500/15 text-red-600'
        : 'bg-[var(--color-bg-subtle)] text-[var(--color-text-secondary)]';

  return (
    <span
      className={`inline-flex shrink-0 items-center gap-1.5 rounded-full px-2.5 py-0.5 font-mono text-xs font-medium tabular ${tone}`}
    >
      <span className="h-1.5 w-1.5 rounded-full bg-current" />
      <span>{label}</span>
    </span>
  );
}

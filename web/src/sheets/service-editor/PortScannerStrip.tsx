import { Radar } from 'lucide-react';
import type { ListeningPort } from '../../lib/types';

export function cleanPortLabel(p: ListeningPort): string {
  return (p.suggested_name || p.process || '')
    .replace(/\uFFFD/g, '')
    .replace(/\s*\(\d+\)\s*$/, '')
    .trim();
}

export function PortScannerStrip({
  loading,
  ports,
  selectedPort,
  onPick
}: {
  loading: boolean;
  ports: ListeningPort[];
  selectedPort: number | null;
  onPick: (p: ListeningPort) => void;
}) {
  if (!loading && ports.length === 0) return null;

  return (
    <div className="space-y-2">
      <div className="flex items-center gap-1.5 text-xs font-semibold text-[var(--kw-text-2)]">
        <Radar className={`h-3.5 w-3.5 text-blue-500 ${loading ? 'animate-spin' : ''}`} />
        <span>{loading ? '正在发现本机运行中的服务…' : '点选运行中的本机端口一键填入'}</span>
      </div>
      {ports.length > 0 && (
        <div
          className={`no-scrollbar flex flex-nowrap items-center gap-2 overflow-x-auto py-0.5 ${
            ports.length > 3 ? 'kw-scroll-mask-x pr-6' : ''
          }`}
        >
          {ports.map((p) => {
            const active = selectedPort !== null && selectedPort === p.port;
            const label = cleanPortLabel(p);
            return (
              <button
                key={`${p.host}:${p.port}`}
                type="button"
                onClick={() => onPick(p)}
                className={`inline-flex h-8 shrink-0 items-center gap-1.5 rounded-full border px-3 text-xs font-medium transition-colors ${
                  active
                    ? 'border-[var(--color-accent-primary)] bg-[var(--color-accent-primary-soft)] text-[var(--color-accent-primary)] shadow-[var(--shadow-sm)]'
                    : 'kw-btn-sec border-[var(--color-border-subtle)] text-[var(--color-text-primary)]'
                }`}
              >
                <span className="h-1.5 w-1.5 shrink-0 rounded-full bg-emerald-600" />
                <span className="font-mono font-semibold">:{p.port}</span>
                {label && <span className="text-[var(--color-text-secondary)]">{label}</span>}
              </button>
            );
          })}
        </div>
      )}
    </div>
  );
}

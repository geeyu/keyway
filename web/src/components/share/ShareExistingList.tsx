import { Clock, Trash2 } from 'lucide-react';
import { fmtTime } from '../../lib/api';
import type { ShareLink } from '../../lib/types';

export function ShareExistingList({
  loading,
  isPageScoped,
  shares,
  onRevoke
}: {
  loading: boolean;
  isPageScoped: boolean;
  shares: ShareLink[];
  onRevoke: (id: string) => void;
}) {
  if (loading) {
    return (
      <div className="flex items-center gap-2 rounded-[var(--radius-sm)] bg-[var(--color-bg-subtle)] px-3.5 py-2.5 text-xs text-[var(--color-text-muted)]">
        <Clock className="h-3.5 w-3.5 shrink-0" />
        <span>正在检查此目标的现有分享…</span>
      </div>
    );
  }
  if (shares.length === 0) return null;

  return (
    <div className="overflow-hidden rounded-[var(--radius-md)] border border-amber-600/25 bg-[var(--color-accent-warn-soft)]">
      <div className="flex items-center gap-2 px-3.5 py-2.5 kw-text-meta font-semibold text-[var(--color-accent-warn)]">
        <span className="h-2 w-2 shrink-0 rounded-full bg-amber-600" />
        <span>
          {isPageScoped
            ? `此页面已有 ${shares.length} 条有效分享`
            : `此应用已有 ${shares.length} 条整站分享`}
        </span>
      </div>
      <div className="divide-y divide-amber-600/15 border-t border-amber-600/15 bg-[var(--color-bg-surface)]">
        {shares.map((s) => (
          <div key={s.id} className="flex items-center justify-between gap-3 px-3.5 py-2.5">
            <div className="min-w-0">
              <div className="truncate kw-text-meta font-medium text-[var(--color-text-primary)]">
                {s.name || (s.slug ? `/s/${s.slug}/` : '随机密链')}
              </div>
              <div className="mt-0.5 font-mono text-xs text-[var(--color-text-muted)] tabular">
                {s.network === 'lan' ? '仅限内网' : '公网'} ·{' '}
                {s.has_passcode ? '口令' : s.slug ? '短链' : '密链'} ·{' '}
                {s.expires_at ? `截止 ${fmtTime(s.expires_at)}` : '永久有效'}
              </div>
            </div>
            <button
              type="button"
              onClick={() => onRevoke(s.id)}
              className="flex h-8 w-8 shrink-0 cursor-pointer items-center justify-center rounded-full text-[var(--color-accent-danger)] transition-colors hover:bg-[var(--color-accent-danger-soft)]"
              title="吊销旧链接"
              aria-label="吊销该分享链接"
            >
              <Trash2 className="h-3.5 w-3.5" />
            </button>
          </div>
        ))}
      </div>
    </div>
  );
}

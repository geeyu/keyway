import { useCallback, useEffect, useMemo, useState } from 'react';
import { Trash2 } from 'lucide-react';
import { toast } from 'sonner';
import { GlassSheet } from '../components/GlassSheet';
import { ServiceAvatar } from '../components/ServiceAvatar';
import { api, fmtTime } from '../lib/api';
import { triggerHaptic } from '../lib/haptics';
import { useKeyway } from '../lib/store';
import type { Service, ShareLink } from '../lib/types';

function formatSharePath(p?: string): string {
  if (!p) return '';
  try {
    return decodeURIComponent(p);
  } catch {
    return p;
  }
}

export function SharesManagerSheet() {
  const { services, confirm, sharesManagerState, closeSharesManager } = useKeyway();
  const { open, serviceId: initialServiceId } = sharesManagerState;

  const [items, setItems] = useState<ShareLink[]>([]);
  const [loading, setLoading] = useState(false);
  const [filterSvcId, setFilterSvcId] = useState('');

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const data = await api<{ shares?: ShareLink[] }>('/api/shares');
      setItems(data.shares || []);
    } catch (err: any) {
      toast.error(`加载临时分享失败：${err.message}`);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    if (!open) return;
    setFilterSvcId(initialServiceId || '');
    void load();
  }, [open, initialServiceId, load]);

  const svcMap = useMemo(() => new Map<string, Service>(services.map((s) => [s.id, s])), [services]);

  const serviceTabs = useMemo(() => {
    const counts = new Map<string, number>();
    for (const sh of items) {
      counts.set(sh.service_id, (counts.get(sh.service_id) || 0) + 1);
    }
    return Array.from(counts.entries()).map(([id, count]) => ({
      id,
      name: svcMap.get(id)?.name || id,
      count
    }));
  }, [items, svcMap]);

  const visibleItems = useMemo(() => {
    if (!filterSvcId) return items;
    return items.filter((sh) => sh.service_id === filterSvcId);
  }, [items, filterSvcId]);

  // If the currently filtered service has no remaining shares after a revoke, fall back to All
  useEffect(() => {
    if (filterSvcId && !loading && items.length > 0 && visibleItems.length === 0) {
      setFilterSvcId('');
    }
  }, [filterSvcId, loading, items.length, visibleItems.length]);

  const revoke = async (sh: ShareLink, svcName: string) => {
    const targetDesc = sh.name || (sh.target_path ? formatSharePath(sh.target_path) : svcName);
    const ok = await confirm({
      title: `吊销「${targetDesc}」临时分享`,
      message: '吊销后链接及已兑换的访客会话将立即失效。',
      confirmLabel: '吊销分享',
      danger: true
    });
    if (!ok) return;
    try {
      await api(`/api/shares/${encodeURIComponent(sh.id)}`, { method: 'DELETE' });
      toast.success('已吊销临时分享');
      await load();
    } catch (err: any) {
      toast.error(err.message);
    }
  };

  return (
    <GlassSheet
      open={open}
      onOpenChange={(v) => {
        if (!v) closeSharesManager();
      }}
      title="临时分享管理"
      subtitle="统一查看与吊销全部生效中的限时分享链接"
      maxWidthClass="max-w-[var(--kw-modal-w-lg)]"
    >
      <div className="space-y-3.5">
        {/* Service Filter Pill Rail (shown when shares span multiple services or a filter is active) */}
        {(serviceTabs.length > 1 || filterSvcId) && items.length > 0 && (
          <div className="no-scrollbar flex flex-nowrap items-center gap-1.5 overflow-x-auto py-0.5">
            <button
              type="button"
              onClick={() => {
                triggerHaptic('selection');
                setFilterSvcId('');
              }}
              className={`h-8 shrink-0 cursor-pointer rounded-full border px-3 text-xs font-medium transition-colors ${
                filterSvcId === ''
                  ? 'border-[var(--color-accent-primary)] bg-[var(--color-accent-primary-soft)] font-semibold text-[var(--color-accent-primary)]'
                  : 'border-[var(--color-border-subtle)] bg-[var(--color-bg-surface)] text-[var(--color-text-secondary)] hover:text-[var(--color-text-primary)]'
              }`}
            >
              全部 ({items.length})
            </button>
            {serviceTabs.map((t) => {
              const active = filterSvcId === t.id;
              return (
                <button
                  key={t.id}
                  type="button"
                  onClick={() => {
                    triggerHaptic('selection');
                    setFilterSvcId(t.id);
                  }}
                  className={`h-8 shrink-0 cursor-pointer rounded-full border px-3 text-xs font-medium transition-colors ${
                    active
                      ? 'border-[var(--color-accent-primary)] bg-[var(--color-accent-primary-soft)] font-semibold text-[var(--color-accent-primary)]'
                      : 'border-[var(--color-border-subtle)] bg-[var(--color-bg-surface)] text-[var(--color-text-secondary)] hover:text-[var(--color-text-primary)]'
                  }`}
                >
                  {t.name} ({t.count})
                </button>
              );
            })}
          </div>
        )}

        <div className="overflow-hidden rounded-[var(--radius-md)] border border-[var(--color-border-subtle)] bg-[var(--color-bg-surface)]">
          {loading ? (
            <div className="p-6 text-center text-[var(--font-size-meta)] text-[var(--color-text-muted)]">
              正在加载…
            </div>
          ) : visibleItems.length === 0 ? (
            <div className="p-6 text-center text-[var(--font-size-meta)] text-[var(--color-text-muted)]">
              当前没有生效中的临时分享链接
            </div>
          ) : (
            <div className="divide-y divide-[var(--color-border-subtle)]">
              {visibleItems.map((sh) => {
                const svc = svcMap.get(sh.service_id);
                const svcName = svc?.name || sh.service_id;
                const usage = sh.max_uses > 0 ? `${sh.used_count}/${sh.max_uses}` : `${sh.used_count}/不限`;
                const isPage = Boolean(sh.target_path);
                return (
                  <div
                    key={sh.id}
                    className="flex items-start justify-between gap-3 px-4 py-3.5"
                  >
                    <div className="flex min-w-0 flex-1 items-start gap-2.5">
                      {svc && (
                        <div className="mt-0.5 shrink-0">
                          <ServiceAvatar svc={svc} size="xs" />
                        </div>
                      )}
                      <div className="min-w-0 flex-1">
                        <div className="flex items-center gap-1.5">
                          <span
                            className={`shrink-0 rounded-full px-2 py-0.5 text-xs font-medium leading-none ${
                              isPage
                                ? 'bg-[var(--color-accent-primary-soft)] text-[var(--color-accent-primary)]'
                                : 'bg-[var(--color-bg-subtle)] text-[var(--color-text-secondary)]'
                            }`}
                          >
                            {isPage ? '单页' : '整站'}
                          </span>
                          <span className="truncate text-sm font-medium text-[var(--color-text-primary)]">
                            {sh.name || svcName}
                          </span>
                        </div>
                        {isPage && (
                          <div className="mt-1 truncate font-mono text-xs text-[var(--color-accent-primary)]">
                            {svcName} · {formatSharePath(sh.target_path)}
                          </div>
                        )}
                        <div className="mt-1 flex flex-wrap items-center gap-x-2.5 gap-y-1 font-mono text-xs text-[var(--color-text-muted)] tabular">
                          {!isPage && <span>{svcName}</span>}
                          <span>次数 {usage}</span>
                          <span>截止 {fmtTime(sh.expires_at)}</span>
                          <span>{sh.allow_ws ? 'HTTP+WS' : '仅 HTTP'}</span>
                        </div>
                      </div>
                    </div>
                    <button
                      type="button"
                      onClick={() => void revoke(sh, svcName)}
                      className="flex h-9 w-9 shrink-0 cursor-pointer items-center justify-center rounded-full text-[var(--color-accent-danger)] transition-colors hover:bg-[var(--color-accent-danger-soft)]"
                      title="吊销分享"
                      aria-label={`吊销 ${svcName} 分享`}
                    >
                      <Trash2 className="h-4 w-4" />
                    </button>
                  </div>
                );
              })}
            </div>
          )}
        </div>
      </div>
    </GlassSheet>
  );
}

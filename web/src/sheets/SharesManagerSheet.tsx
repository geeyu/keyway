import { useCallback, useEffect, useMemo, useState } from 'react';
import { Copy, Folder, Globe, Link2, Lock, Plus, Trash2, Wifi } from 'lucide-react';
import { toast } from 'sonner';
import { GlassSheet } from '../components/GlassSheet';
import { ServiceAvatar } from '../components/ServiceAvatar';
import { api, copyText, fmtTime, lanOrigin, publicOrigin } from '../lib/api';
import { triggerHaptic } from '../lib/haptics';
import { useKeyway } from '../lib/store';
import type { Service, ShareCapability, ShareLink, ShareNetwork } from '../lib/types';

function formatSharePath(p?: string): string {
  if (!p) return '';
  try {
    return decodeURIComponent(p);
  } catch {
    return p;
  }
}

const CAP_LABELS: Record<ShareCapability, string> = {
  readonly: '只读',
  interactive: '可写',
  realtime: '实时 WS'
};

export function SharesManagerSheet() {
  const { services, settings, confirm, sharesManagerState, closeSharesManager } = useKeyway();
  const { open, serviceId: initialServiceId } = sharesManagerState;

  const [items, setItems] = useState<ShareLink[]>([]);
  const [loading, setLoading] = useState(false);
  const [filterKey, setFilterKey] = useState('');

  // Standalone Share Creator (decoupled from Services: share ANY internal URL or local file/dir directly!)
  const [createOpen, setCreateOpen] = useState(false);
  const [targetKind, setTargetKind] = useState<'upstream' | 'static'>('upstream');
  const [targetURL, setTargetURL] = useState('');
  const [shareName, setShareName] = useState('');
  const [shareSlug, setShareSlug] = useState('');
  const [network, setNetwork] = useState<ShareNetwork>('public');
  const [capability, setCapability] = useState<ShareCapability>('readonly');
  const [passcode, setPasscode] = useState('');
  const [permanent, setPermanent] = useState(false);
  const [ttlMinutes, setTtlMinutes] = useState(10080);
  const [maxUses, setMaxUses] = useState('');
  const [creating, setCreating] = useState(false);
  const [createdBanner, setCreatedBanner] = useState<{ url: string; passcode?: string } | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const data = await api<{ shares?: ShareLink[] }>('/_/api/shares');
      setItems(data.shares || []);
    } catch (err: any) {
      toast.error(`加载分享列表失败：${err.message}`);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    if (!open) return;
    setFilterKey(initialServiceId || '');
    setCreateOpen(false);
    setCreatedBanner(null);
    void load();
  }, [open, initialServiceId, load]);

  const svcMap = useMemo(() => new Map<string, Service>(services.map((s) => [s.id, s])), [services]);

  const filterTabs = useMemo(() => {
    const counts = new Map<string, { label: string; count: number }>();
    for (const sh of items) {
      const k = sh.target_type === 'service' ? sh.service_id || '__service__' : `__${sh.target_type}__`;
      const label =
        sh.target_type === 'service'
          ? svcMap.get(sh.service_id || '')?.name || sh.service_id || '服务'
          : sh.target_type === 'static'
            ? '本地静态'
            : '直连代理';
      const cur = counts.get(k);
      counts.set(k, { label, count: (cur?.count || 0) + 1 });
    }
    return Array.from(counts.entries()).map(([id, v]) => ({ id, ...v }));
  }, [items, svcMap]);

  const visibleItems = useMemo(() => {
    if (!filterKey) return items;
    return items.filter((sh) => {
      const k = sh.target_type === 'service' ? sh.service_id || '__service__' : `__${sh.target_type}__`;
      return k === filterKey;
    });
  }, [items, filterKey]);

  const handleCreateStandalone = async () => {
    const raw = targetURL.trim();
    if (!raw) {
      toast.error(targetKind === 'static' ? '请填写服务器本地文件或目录绝对路径' : '请填写内网目标 URL（如 http://127.0.0.1:8899/report/）');
      return;
    }
    setCreating(true);
    try {
      const data = await api<{ share_url: string; passcode?: string }>('/_/api/shares', {
        method: 'POST',
        body: {
          target_type: targetKind,
          target_url: raw,
          name: shareName.trim(),
          slug: shareSlug.trim(),
          network,
          capability: targetKind === 'static' ? 'readonly' : capability,
          passcode: passcode.trim(),
          max_uses: Math.max(0, Number(maxUses) || 0),
          ttl_minutes: permanent ? 0 : ttlMinutes,
          permanent
        }
      });
      const shownCode = data.passcode || (passcode.trim() && passcode.trim().toLowerCase() !== 'auto' ? passcode.trim() : undefined);
      setCreatedBanner({ url: data.share_url, passcode: shownCode });
      await copyText(shownCode ? `${data.share_url}\n访问口令：${shownCode}` : data.share_url, '已创建并复制独立分享链接');
      setTargetURL('');
      setShareName('');
      setShareSlug('');
      setPasscode('');
      setMaxUses('');
      await load();
    } catch (err: any) {
      toast.error(err.message || '创建分享失败');
    } finally {
      setCreating(false);
    }
  };

  const revoke = async (sh: ShareLink, label: string) => {
    const ok = await confirm({
      title: `吊销「${label}」分享`,
      message: '吊销后 /s/<key>/ 链接及所有已解锁访客将立即失效。',
      confirmLabel: '吊销分享',
      danger: true
    });
    if (!ok) return;
    try {
      await api(`/_/api/shares/${encodeURIComponent(sh.id)}`, { method: 'DELETE' });
      toast.success('已吊销分享');
      await load();
    } catch (err: any) {
      toast.error(err.message);
    }
  };

  const buildSlugLink = (sh: ShareLink): string => {
    if (!sh.slug) return '';
    const origin = sh.network === 'lan' ? lanOrigin(settings) || window.location.origin : publicOrigin(settings);
    return `${origin.replace(/\/+$/, '')}/s/${sh.slug}/`;
  };

  return (
    <GlassSheet
      open={open}
      onOpenChange={(v) => {
        if (!v) closeSharesManager();
      }}
      title="对外分享中心"
      subtitle="统一管理全部 /s/<key>/ 代理分享，支持任意内网链接、本地静态与永久/口令/仅内网策略"
      maxWidthClass="max-w-[var(--kw-modal-w-lg)]"
    >
      <div className="space-y-3.5">
        {/* Top Action Bar: Create Standalone Share (decoupled from Services!) */}
        <div className="flex items-center justify-between gap-2">
          <button
            type="button"
            onClick={() => {
              triggerHaptic('selection');
              setCreateOpen((v) => !v);
            }}
            className="kw-btn-primary h-9 rounded-full px-3.5 text-xs"
          >
            <Plus className="h-3.5 w-3.5" />
            <span>{createOpen ? '收起新建表单' : '新建独立分享（任意链接 / 本地文件）'}</span>
          </button>
          <span className="font-mono text-xs text-[var(--color-text-muted)] tabular">
            共 {items.length} 条生效中
          </span>
        </div>

        {/* Standalone Share Creator Panel */}
        {createOpen && (
          <div className="space-y-3 rounded-[var(--radius-md)] border border-[var(--color-border-subtle)] bg-[var(--color-bg-surface)] p-4">
            {createdBanner && (
              <div className="space-y-1.5 rounded-[var(--radius-sm)] border border-emerald-600/25 bg-[var(--color-accent-ok-soft)] p-3 text-xs">
                <div className="font-semibold text-[var(--color-accent-ok)]">已生成并复制独立分享链接</div>
                <code className="block break-all font-mono text-[var(--color-text-primary)]">{createdBanner.url}</code>
                {createdBanner.passcode && (
                  <div className="font-mono text-[var(--color-text-secondary)]">
                    访问口令：<strong>{createdBanner.passcode}</strong>
                  </div>
                )}
              </div>
            )}

            <div className="kw-segmented grid w-full grid-cols-2">
              <button
                type="button"
                data-active={targetKind === 'upstream' ? 'true' : 'false'}
                onClick={() => setTargetKind('upstream')}
                className="kw-seg-btn w-full text-xs"
              >
                <Link2 className="h-3.5 w-3.5" />
                <span>代理任意内网链接</span>
              </button>
              <button
                type="button"
                data-active={targetKind === 'static' ? 'true' : 'false'}
                onClick={() => setTargetKind('static')}
                className="kw-seg-btn w-full text-xs"
              >
                <Folder className="h-3.5 w-3.5" />
                <span>托管本地文件 / 目录</span>
              </button>
            </div>

            <div className="space-y-1">
              <label className="text-xs font-medium text-[var(--color-text-secondary)]">
                {targetKind === 'static' ? '服务器本地文件或目录绝对路径' : '原始内网地址（不创建 Service，纯代理）'}
              </label>
              <input
                type="text"
                className="kw-input font-mono"
                value={targetURL}
                onChange={(e) => setTargetURL(e.target.value)}
                placeholder={
                  targetKind === 'static'
                    ? '/home/user/reports/demo/ 或 /path/to/index.html'
                    : 'http://127.0.0.1:8899/my-report/ 或 http://10.0.0.5:3000/'
                }
              />
            </div>

            <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-3">
              <input
                type="text"
                className="kw-input font-mono text-xs"
                value={shareSlug}
                onChange={(e) => setShareSlug(e.target.value)}
                placeholder="短名 slug（留空随机密链）"
              />
              <input
                type="text"
                className="kw-input font-mono text-xs"
                value={passcode}
                onChange={(e) => setPasscode(e.target.value)}
                placeholder="口令（留空免密 / auto）"
              />
              <input
                type="text"
                className="kw-input text-xs"
                value={shareName}
                onChange={(e) => setShareName(e.target.value)}
                placeholder="备注名称（可选）"
              />
            </div>

            <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-3">
              <div className="kw-segmented grid w-full grid-cols-2">
                <button
                  type="button"
                  data-active={network === 'public' ? 'true' : 'false'}
                  onClick={() => setNetwork('public')}
                  className="kw-seg-btn w-full text-xs"
                >
                  公网+内网
                </button>
                <button
                  type="button"
                  data-active={network === 'lan' ? 'true' : 'false'}
                  onClick={() => setNetwork('lan')}
                  className="kw-seg-btn w-full text-xs"
                >
                  仅内网
                </button>
              </div>
              <div className="kw-segmented grid w-full grid-cols-3">
                {[
                  { label: '24h', min: 1440, perm: false },
                  { label: '7天', min: 10080, perm: false },
                  { label: '永久', min: 0, perm: true }
                ].map((t) => (
                  <button
                    key={t.label}
                    type="button"
                    data-active={(t.perm ? permanent : !permanent && ttlMinutes === t.min) ? 'true' : 'false'}
                    onClick={() => {
                      setPermanent(t.perm);
                      if (!t.perm) setTtlMinutes(t.min);
                    }}
                    className="kw-seg-btn w-full px-1 text-xs"
                  >
                    {t.label}
                  </button>
                ))}
              </div>
              <input
                type="number"
                min={0}
                className="kw-input font-mono text-xs"
                value={maxUses}
                onChange={(e) => setMaxUses(e.target.value)}
                placeholder="限次（0 不限）"
              />
            </div>

            {targetKind === 'upstream' && (
              <div className="kw-segmented grid w-full grid-cols-3">
                {(['readonly', 'interactive', 'realtime'] as ShareCapability[]).map((c) => (
                  <button
                    key={c}
                    type="button"
                    data-active={capability === c ? 'true' : 'false'}
                    onClick={() => setCapability(c)}
                    className="kw-seg-btn w-full text-xs"
                  >
                    {CAP_LABELS[c]}
                  </button>
                ))}
              </div>
            )}

            <button
              type="button"
              disabled={creating}
              onClick={() => void handleCreateStandalone()}
              className="kw-btn-primary h-10 w-full rounded-full text-xs"
            >
              {creating ? '正在生成…' : '立即生成独立分享并复制'}
            </button>
          </div>
        )}

        {/* Filter Pills */}
        {(filterTabs.length > 1 || filterKey) && items.length > 0 && (
          <div className="no-scrollbar flex flex-nowrap items-center gap-1.5 overflow-x-auto py-0.5">
            <button
              type="button"
              onClick={() => {
                triggerHaptic('selection');
                setFilterKey('');
              }}
              className={`h-8 shrink-0 cursor-pointer rounded-full border px-3 text-xs font-medium transition-colors ${
                filterKey === ''
                  ? 'border-[var(--color-accent-primary)] bg-[var(--color-accent-primary-soft)] font-semibold text-[var(--color-accent-primary)]'
                  : 'border-[var(--color-border-subtle)] bg-[var(--color-bg-surface)] text-[var(--color-text-secondary)] hover:text-[var(--color-text-primary)]'
              }`}
            >
              全部 ({items.length})
            </button>
            {filterTabs.map((t) => (
              <button
                key={t.id}
                type="button"
                onClick={() => {
                  triggerHaptic('selection');
                  setFilterKey(t.id);
                }}
                className={`h-8 shrink-0 cursor-pointer rounded-full border px-3 text-xs font-medium transition-colors ${
                  filterKey === t.id
                    ? 'border-[var(--color-accent-primary)] bg-[var(--color-accent-primary-soft)] font-semibold text-[var(--color-accent-primary)]'
                    : 'border-[var(--color-border-subtle)] bg-[var(--color-bg-surface)] text-[var(--color-text-secondary)] hover:text-[var(--color-text-primary)]'
                }`}
              >
                {t.label} ({t.count})
              </button>
            ))}
          </div>
        )}

        {/* Shares List */}
        <div className="overflow-hidden rounded-[var(--radius-md)] border border-[var(--color-border-subtle)] bg-[var(--color-bg-surface)]">
          {loading ? (
            <div className="p-6 text-center text-[var(--font-size-meta)] text-[var(--color-text-muted)]">
              正在加载…
            </div>
          ) : visibleItems.length === 0 ? (
            <div className="p-6 text-center text-[var(--font-size-meta)] text-[var(--color-text-muted)]">
              当前没有生效中的分享链接
            </div>
          ) : (
            <div className="divide-y divide-[var(--color-border-subtle)]">
              {visibleItems.map((sh) => {
                const svc = sh.service_id ? svcMap.get(sh.service_id) : undefined;
                const targetDesc =
                  sh.target_type === 'service'
                    ? `${svc?.name || sh.service_id}${sh.target_path ? ` · ${formatSharePath(sh.target_path)}` : ''}`
                    : sh.target_url || '';
                const title = sh.name || (sh.slug ? `/s/${sh.slug}/` : targetDesc || sh.id);
                const usage = sh.max_uses > 0 ? `${sh.used_count}/${sh.max_uses}` : `${sh.used_count}/不限`;
                const slugLink = buildSlugLink(sh);
                return (
                  <div key={sh.id} className="flex items-start justify-between gap-3 px-4 py-3.5">
                    <div className="flex min-w-0 flex-1 items-start gap-2.5">
                      {svc && (
                        <div className="mt-0.5 shrink-0">
                          <ServiceAvatar svc={svc} size="xs" />
                        </div>
                      )}
                      <div className="min-w-0 flex-1">
                        <div className="flex flex-wrap items-center gap-1.5">
                          <span className="shrink-0 rounded-full bg-[var(--color-bg-subtle)] px-2 py-0.5 text-[11px] font-medium text-[var(--color-text-secondary)]">
                            {sh.target_type === 'static' ? '静态' : sh.target_type === 'upstream' ? '直连代理' : '服务'}
                          </span>
                          <span
                            className={`inline-flex shrink-0 items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-medium ${
                              sh.network === 'lan'
                                ? 'bg-[var(--color-accent-ok-soft)] text-[var(--color-accent-ok)]'
                                : 'bg-[var(--color-accent-primary-soft)] text-[var(--color-accent-primary)]'
                            }`}
                          >
                            {sh.network === 'lan' ? <Wifi className="h-3 w-3" /> : <Globe className="h-3 w-3" />}
                            {sh.network === 'lan' ? '仅内网' : '公网'}
                          </span>
                          {sh.has_passcode && (
                            <span className="inline-flex shrink-0 items-center gap-1 rounded-full bg-[var(--color-accent-warn-soft)] px-2 py-0.5 text-[11px] font-medium text-[var(--color-accent-warn)]">
                              <Lock className="h-3 w-3" />
                              口令
                            </span>
                          )}
                          <span className="truncate text-sm font-medium text-[var(--color-text-primary)]">
                            {title}
                          </span>
                        </div>
                        {targetDesc && (
                          <div className="mt-1 truncate font-mono text-xs text-[var(--color-accent-primary)]">
                            {sh.slug ? `/s/${sh.slug}/ → ` : ''}
                            {targetDesc}
                          </div>
                        )}
                        <div className="mt-1 flex flex-wrap items-center gap-x-2.5 gap-y-1 font-mono text-xs text-[var(--color-text-muted)] tabular">
                          <span>{CAP_LABELS[sh.capability] || '只读'}</span>
                          <span>次数 {usage}</span>
                          <span>{sh.expires_at ? `截止 ${fmtTime(sh.expires_at)}` : '永久有效'}</span>
                        </div>
                      </div>
                    </div>
                    <div className="flex shrink-0 items-center gap-1">
                      {slugLink && (
                        <button
                          type="button"
                          onClick={() => void copyText(slugLink, '已复制短链地址')}
                          className="flex h-9 w-9 cursor-pointer items-center justify-center rounded-full text-[var(--color-text-secondary)] transition-colors hover:bg-[var(--color-bg-subtle)]"
                          title="复制短链地址"
                          aria-label="复制短链地址"
                        >
                          <Copy className="h-3.5 w-3.5" />
                        </button>
                      )}
                      <button
                        type="button"
                        onClick={() => void revoke(sh, title)}
                        className="flex h-9 w-9 cursor-pointer items-center justify-center rounded-full text-[var(--color-accent-danger)] transition-colors hover:bg-[var(--color-accent-danger-soft)]"
                        title="吊销分享"
                        aria-label={`吊销 ${title} 分享`}
                      >
                        <Trash2 className="h-4 w-4" />
                      </button>
                    </div>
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

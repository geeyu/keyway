import { useEffect, useMemo, useRef, useState } from 'react';
import {
  Check,
  ChevronDown,
  ChevronRight,
  Clock,
  Copy,
  FileText,
  Globe,
  History,
  Lock,
  Share,
  Shield,
  Trash2,
  Wifi
} from 'lucide-react';
import { AnimatePresence, motion } from 'motion/react';
import { toast } from 'sonner';
import { GlassSheet } from '../components/GlassSheet';
import { ServiceAvatar } from '../components/ServiceAvatar';
import { api, copyText, fmtTime, serviceAccessMode } from '../lib/api';
import { triggerHaptic } from '../lib/haptics';
import { useKeyway } from '../lib/store';
import type { Service, ShareCapability, ShareLink, ShareNetwork } from '../lib/types';

const TTL_PRESETS = [
  { label: '1 小时', minutes: 60, permanent: false },
  { label: '24 小时', minutes: 1440, permanent: false },
  { label: '7 天', minutes: 10080, permanent: false },
  { label: '30 天', minutes: 43200, permanent: false },
  { label: '永久', minutes: 0, permanent: true }
];

const CAP_OPTIONS: Array<{ value: ShareCapability; label: string; desc: string }> = [
  { value: 'readonly', label: '只读浏览', desc: '仅 GET/HEAD，拦截写操作与 WS（默认最安全）' },
  { value: 'interactive', label: '可交互写', desc: '放行 POST/PUT/DELETE 表单与 API' },
  { value: 'realtime', label: '全功能 + WS', desc: '放行全部 HTTP 方法与 WebSocket' }
];

function formatSharePath(p?: string): string {
  if (!p) return '';
  try {
    return decodeURIComponent(p);
  } catch {
    return p;
  }
}

function normalizeSharePath(p?: string): string {
  const raw = formatSharePath((p || '').trim()).trim();
  if (!raw || raw === '/') return '';
  const withLead = raw.startsWith('/') ? raw : `/${raw}`;
  return withLead.replace(/\/{2,}/g, '/').replace(/\/+$/, '');
}

export function ShareSheet() {
  const { shareSvc, shareContext, setShareSvc, openSharesManager } = useKeyway();
  const [scopeMode, setScopeMode] = useState<'page' | 'service'>('service');
  const [customPath, setCustomPath] = useState('');
  const [network, setNetwork] = useState<ShareNetwork>('public');
  const [ttlMinutes, setTtlMinutes] = useState(10080);
  const [permanent, setPermanent] = useState(false);
  const [capability, setCapability] = useState<ShareCapability>('readonly');
  const [moreOpen, setMoreOpen] = useState(false);
  const [name, setName] = useState('');
  const [slug, setSlug] = useState('');
  const [passcode, setPasscode] = useState('');
  const [maxUses, setMaxUses] = useState('');
  const [creating, setCreating] = useState(false);
  const [createdResult, setCreatedResult] = useState<{
    share_url: string;
    public_url?: string;
    lan_url?: string;
    passcode?: string;
    network: ShareNetwork;
    scope: string;
  } | null>(null);
  const [shares, setShares] = useState<ShareLink[]>([]);
  const [sharesLoading, setSharesLoading] = useState(false);

  const loadShares = async (svcId: string) => {
    setSharesLoading(true);
    try {
      const data = await api<{ shares?: ShareLink[] }>(`/_/api/shares?service_id=${encodeURIComponent(svcId)}`);
      setShares(data.shares || []);
    } catch {
      setShares([]);
    } finally {
      setSharesLoading(false);
    }
  };

  useEffect(() => {
    if (!shareSvc) return;
    const hasPage = Boolean(shareContext?.targetPath);
    const isLanOnly = serviceAccessMode(shareSvc) === 'lan_only';
    setScopeMode(hasPage ? 'page' : 'service');
    setCustomPath(hasPage ? shareContext!.targetPath : '');
    setNetwork(isLanOnly ? 'lan' : 'public');
    setTtlMinutes(10080);
    setPermanent(false);
    setCapability('readonly');
    setMoreOpen(false);
    setName('');
    setSlug('');
    setPasscode('');
    setMaxUses('');
    setCreatedResult(null);
    void loadShares(shareSvc.id);
  }, [shareSvc, shareContext]);

  const lastRef = useRef<Service | null>(null);
  if (shareSvc) lastRef.current = shareSvc;
  const svc = shareSvc || lastRef.current;
  const isLanOnlySvc = svc ? serviceAccessMode(svc) === 'lan_only' : false;

  const hasDetectedPage = Boolean(shareContext?.targetPath);
  const effectiveTargetPath = hasDetectedPage
    ? scopeMode === 'page'
      ? (shareContext?.targetPath || '').trim()
      : ''
    : customPath.trim();
  const isPageScoped = Boolean(effectiveTargetPath);

  const { matchingShares, otherSharesCount } = useMemo(() => {
    const want = normalizeSharePath(effectiveTargetPath);
    const matched: ShareLink[] = [];
    for (const s of shares) {
      if (normalizeSharePath(s.target_path) === want) {
        matched.push(s);
      }
    }
    return {
      matchingShares: matched,
      otherSharesCount: Math.max(0, shares.length - matched.length)
    };
  }, [shares, effectiveTargetPath]);

  const advancedSummary = useMemo(() => {
    const parts: string[] = [];
    if (slug.trim()) parts.push(`/s/${slug.trim()}/`);
    if (passcode.trim()) parts.push('已设口令');
    const maxN = Math.max(0, Number(maxUses) || 0);
    if (maxN > 0) parts.push(`限 ${maxN} 次`);
    const capLabel = CAP_OPTIONS.find((c) => c.value === capability)?.label || '只读浏览';
    parts.push(capLabel);
    return parts.join(' · ');
  }, [slug, passcode, maxUses, capability]);

  const canNativeShare = typeof navigator !== 'undefined' && typeof navigator.share === 'function';

  const handleCreate = async () => {
    if (!svc) return;
    setCreating(true);
    try {
      const effectiveName =
        name.trim() || (isPageScoped && shareContext?.pageTitle ? shareContext.pageTitle : '');
      const data = await api<{
        share_url: string;
        public_url?: string;
        lan_url?: string;
        passcode?: string;
      }>('/_/api/shares', {
        method: 'POST',
        body: {
          target_type: 'service',
          service_id: svc.id,
          name: effectiveName,
          slug: slug.trim(),
          target_path: effectiveTargetPath,
          network: isLanOnlySvc ? 'lan' : network,
          capability,
          passcode: passcode.trim(),
          max_uses: Math.max(0, Number(maxUses) || 0),
          ttl_minutes: permanent ? 0 : ttlMinutes,
          permanent
        }
      });
      const shownPasscode = data.passcode || (passcode.trim() && passcode.trim().toLowerCase() !== 'auto' ? passcode.trim() : undefined);
      setCreatedResult({
        share_url: data.share_url,
        public_url: data.public_url,
        lan_url: data.lan_url,
        passcode: shownPasscode,
        network: isLanOnlySvc ? 'lan' : network,
        scope: effectiveTargetPath
      });
      setName('');
      const copyPayload = shownPasscode ? `${data.share_url}\n访问口令：${shownPasscode}` : data.share_url;
      await copyText(copyPayload, shownPasscode ? '已生成并复制链接与口令' : '已生成并复制分享链接');
      void loadShares(svc.id);
    } catch (err: any) {
      toast.error(err.message || '生成失败');
    } finally {
      setCreating(false);
    }
  };

  const handleNativeShare = async () => {
    if (!createdResult?.share_url || !svc || !canNativeShare) return;
    try {
      const title =
        createdResult.scope && shareContext?.pageTitle ? shareContext.pageTitle : svc.name;
      await navigator.share({
        title,
        text: createdResult.passcode ? `访问口令：${createdResult.passcode}` : undefined,
        url: createdResult.share_url
      });
    } catch {
      // User dismissed OS share sheet
    }
  };

  const handleRevoke = async (id: string) => {
    try {
      await api(`/_/api/shares/${encodeURIComponent(id)}`, { method: 'DELETE' });
      toast.success('已吊销该分享链接');
      if (svc) void loadShares(svc.id);
    } catch (err: any) {
      toast.error(err.message || '吊销失败');
    }
  };

  const handleOpenUnifiedManager = () => {
    triggerHaptic('selection');
    const svcId = svc?.id;
    setShareSvc(null);
    window.setTimeout(() => openSharesManager(svcId), 60);
  };

  return (
    <GlassSheet
      open={Boolean(shareSvc)}
      onOpenChange={(v) => {
        if (!v) setShareSvc(null);
      }}
      lead={svc ? <ServiceAvatar svc={svc} size="sm" /> : undefined}
      title={
        isPageScoped
          ? '分享当前页面'
          : svc
            ? `分享「${svc.name}」`
            : '对外分享'
      }
      subtitle="通过 /s/<key>/ 独立代理直出，复制地址栏转发始终有效"
      maxWidthClass="max-w-[var(--kw-modal-w-md)]"
      footer={
        <button
          type="button"
          disabled={creating}
          onClick={() => void handleCreate()}
          className="kw-btn-primary h-11 w-full rounded-full text-sm"
        >
          {creating
            ? '正在生成…'
            : createdResult
              ? '再生成一个并复制'
              : '生成分享链接并复制'}
        </button>
      }
    >
      <div className="space-y-4">
        {/* Generated Link Highlight Card */}
        {createdResult && (
          <div className="space-y-2.5 rounded-[var(--radius-md)] border border-emerald-600/25 bg-[var(--color-accent-ok-soft)] p-3.5">
            <div className="flex items-center gap-1.5 text-[var(--font-size-meta)] font-semibold text-[var(--color-accent-ok)]">
              <Check className="h-4 w-4 shrink-0" />
              <span>
                {createdResult.network === 'lan'
                  ? '仅内网分享链接已复制（公网访问将被拦截）'
                  : '分享链接已复制，访客打开不暴露内部路径'}
              </span>
            </div>
            <code className="block break-all rounded-[var(--radius-sm)] border border-[var(--color-border-subtle)] bg-[var(--color-bg-surface)] px-3 py-2 font-mono text-xs text-[var(--color-text-primary)]">
              {createdResult.share_url}
            </code>
            {createdResult.lan_url && createdResult.lan_url !== createdResult.share_url && (
              <div className="flex items-center justify-between gap-2 rounded-[var(--radius-sm)] border border-[var(--color-border-subtle)] bg-[var(--color-bg-surface)] px-3 py-1.5 text-xs">
                <span className="truncate font-mono text-[var(--color-text-secondary)]">
                  内网：{createdResult.lan_url}
                </span>
                <button
                  type="button"
                  onClick={() => void copyText(createdResult.lan_url!, '已复制内网分享链接')}
                  className="shrink-0 font-medium text-[var(--color-accent-primary)]"
                >
                  复制
                </button>
              </div>
            )}
            {createdResult.passcode && (
              <div className="flex items-center justify-between gap-2 rounded-[var(--radius-sm)] border border-amber-600/25 bg-[var(--color-bg-surface)] px-3 py-1.5 text-xs">
                <span className="flex items-center gap-1.5 font-medium text-[var(--color-text-primary)]">
                  <Lock className="h-3.5 w-3.5 text-amber-600" />
                  访问口令：<code className="font-mono font-bold tracking-wider">{createdResult.passcode}</code>
                </span>
                <button
                  type="button"
                  onClick={() => void copyText(createdResult.passcode!, '已复制访问口令')}
                  className="shrink-0 font-medium text-[var(--color-accent-primary)]"
                >
                  复制口令
                </button>
              </div>
            )}
            <div className="flex items-center gap-2">
              <button
                type="button"
                onClick={() =>
                  void copyText(
                    createdResult.passcode
                      ? `${createdResult.share_url}\n访问口令：${createdResult.passcode}`
                      : createdResult.share_url,
                    '已再次复制'
                  )
                }
                className="kw-btn-primary h-9 flex-1 rounded-full text-[var(--font-size-meta)]"
              >
                <Copy className="h-3.5 w-3.5" />
                <span>{createdResult.passcode ? '复制链接+口令' : '复制链接'}</span>
              </button>
              {canNativeShare && (
                <button
                  type="button"
                  onClick={() => void handleNativeShare()}
                  className="kw-btn-sec h-9 flex-1 rounded-full text-[var(--font-size-meta)]"
                >
                  <Share className="h-3.5 w-3.5" />
                  <span>系统分享</span>
                </button>
              )}
            </div>
          </div>
        )}

        {/* Scope Selector */}
        {hasDetectedPage && (
          <div className="space-y-2">
            <div className="px-0.5 text-[var(--font-size-meta)] font-medium text-[var(--color-text-primary)]">
              分享范围
            </div>
            <div className="kw-segmented grid w-full grid-cols-2">
              <button
                type="button"
                data-active={scopeMode === 'page' ? 'true' : 'false'}
                onClick={() => {
                  triggerHaptic('selection');
                  setScopeMode('page');
                  setCreatedResult(null);
                }}
                className="kw-seg-btn w-full"
              >
                <FileText className="h-3.5 w-3.5" />
                <span>仅分享当前页</span>
              </button>
              <button
                type="button"
                data-active={scopeMode === 'service' ? 'true' : 'false'}
                onClick={() => {
                  triggerHaptic('selection');
                  setScopeMode('service');
                  setCreatedResult(null);
                }}
                className="kw-seg-btn w-full"
              >
                <Globe className="h-3.5 w-3.5" />
                <span>分享整个应用</span>
              </button>
            </div>
            {scopeMode === 'page' && (
              <div className="rounded-[var(--radius-md)] border border-[var(--color-border-subtle)] bg-[var(--color-bg-canvas)] px-3.5 py-2.5">
                {shareContext?.pageTitle && (
                  <div className="truncate text-[var(--font-size-meta)] font-medium text-[var(--color-text-primary)]">
                    {shareContext.pageTitle}
                  </div>
                )}
                <div className="mt-0.5 break-all font-mono text-xs text-[var(--color-accent-primary)]">
                  {formatSharePath(shareContext?.targetPath)}
                </div>
              </div>
            )}
          </div>
        )}

        {/* Network Scope Selector (Public+LAN vs LAN-only) */}
        <div className="space-y-2">
          <div className="flex items-center justify-between px-0.5">
            <span className="text-[var(--font-size-meta)] font-medium text-[var(--color-text-primary)]">
              网络范围
            </span>
            {isLanOnlySvc && (
              <span className="text-xs text-[var(--color-text-muted)]">服务已锁定仅内网</span>
            )}
          </div>
          <div className="kw-segmented grid w-full grid-cols-2">
            <button
              type="button"
              disabled={isLanOnlySvc}
              data-active={network === 'public' ? 'true' : 'false'}
              onClick={() => {
                triggerHaptic('selection');
                setNetwork('public');
              }}
              className="kw-seg-btn w-full disabled:opacity-45"
            >
              <Globe className="h-3.5 w-3.5" />
              <span>公网 + 内网</span>
            </button>
            <button
              type="button"
              data-active={network === 'lan' ? 'true' : 'false'}
              onClick={() => {
                triggerHaptic('selection');
                setNetwork('lan');
              }}
              className="kw-seg-btn w-full"
            >
              <Wifi className="h-3.5 w-3.5" />
              <span>仅内网可访问</span>
            </button>
          </div>
        </div>

        {/* Duration Selector (including Permanent) */}
        <div className="space-y-2">
          <div className="px-0.5 text-[var(--font-size-meta)] font-medium text-[var(--color-text-primary)]">
            有效期
          </div>
          <div className="kw-segmented grid w-full grid-cols-5">
            {TTL_PRESETS.map((p) => {
              const active = p.permanent ? permanent : !permanent && ttlMinutes === p.minutes;
              return (
                <button
                  key={p.label}
                  type="button"
                  data-active={active ? 'true' : 'false'}
                  onClick={() => {
                    triggerHaptic('selection');
                    setPermanent(p.permanent);
                    if (!p.permanent) setTtlMinutes(p.minutes);
                  }}
                  className="kw-seg-btn w-full px-1 text-xs"
                >
                  {p.label}
                </button>
              );
            })}
          </div>
        </div>

        {/* Focused Exact-Target Existing Share Status */}
        {sharesLoading ? (
          <div className="flex items-center gap-2 rounded-[var(--radius-md)] border border-[var(--color-border-subtle)] bg-[var(--color-bg-canvas)] px-3.5 py-2.5 text-xs text-[var(--color-text-muted)]">
            <Clock className="h-3.5 w-3.5 shrink-0" />
            <span>正在检查此链接的分享状态…</span>
          </div>
        ) : matchingShares.length > 0 ? (
          <div className="overflow-hidden rounded-[var(--radius-md)] border border-amber-600/25 bg-[var(--color-accent-warn-soft)]">
            <div className="flex items-center justify-between gap-2 px-3.5 py-2.5">
              <div className="flex items-center gap-2 text-[var(--font-size-meta)] font-semibold text-[var(--color-accent-warn)]">
                <span className="h-2 w-2 shrink-0 rounded-full bg-amber-600" />
                <span>
                  {isPageScoped
                    ? `此页面已有 ${matchingShares.length} 条有效分享`
                    : `此应用已有 ${matchingShares.length} 条整站分享`}
                </span>
              </div>
            </div>
            <div className="divide-y divide-amber-600/15 border-t border-amber-600/15 bg-[var(--color-bg-surface)]">
              {matchingShares.map((s) => (
                <div
                  key={s.id}
                  className="flex items-center justify-between gap-3 px-3.5 py-2.5"
                >
                  <div className="min-w-0">
                    <div className="truncate text-[var(--font-size-meta)] font-medium text-[var(--color-text-primary)]">
                      {s.name || (s.slug ? `/s/${s.slug}/` : '随机密链')}
                    </div>
                    <div className="mt-0.5 font-mono text-xs text-[var(--color-text-muted)] tabular">
                      {s.network === 'lan' ? '仅内网' : '公网'} · {s.has_passcode ? '口令' : s.slug ? '短链' : '密链'} ·{' '}
                      {s.expires_at ? `截止 ${fmtTime(s.expires_at)}` : '永久有效'}
                    </div>
                  </div>
                  <button
                    type="button"
                    onClick={() => void handleRevoke(s.id)}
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
        ) : null}

        {/* Progressive Security & Custom Options */}
        <div className="overflow-hidden rounded-[var(--radius-md)] border border-[var(--color-border-subtle)] bg-[var(--color-bg-surface)]">
          <button
            type="button"
            onClick={() => setMoreOpen((v) => !v)}
            className="flex h-11 w-full cursor-pointer items-center justify-between gap-2 px-4 text-left transition-colors hover:bg-[var(--color-bg-canvas)]"
          >
            <span className="flex shrink-0 items-center gap-1.5 text-[var(--font-size-meta)] font-medium text-[var(--color-text-primary)]">
              <Shield className="h-3.5 w-3.5 text-[var(--color-text-muted)]" />
              <span>口令 · 短链 · 权限</span>
            </span>
            <span className="flex min-w-0 items-center gap-1.5 text-xs text-[var(--color-text-muted)]">
              <span className="truncate">{advancedSummary}</span>
              <ChevronDown
                className={`h-4 w-4 shrink-0 transition-transform ${moreOpen ? 'rotate-180' : ''}`}
              />
            </span>
          </button>
          <AnimatePresence initial={false}>
            {moreOpen && (
              <motion.div
                initial={{ opacity: 0, height: 0 }}
                animate={{ opacity: 1, height: 'auto' }}
                exit={{ opacity: 0, height: 0 }}
                transition={{ duration: 0.16, ease: [0.2, 0, 0, 1] }}
                className="overflow-hidden border-t border-[var(--color-border-subtle)]"
              >
                <div className="space-y-3 p-4">
                  <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                    <div className="space-y-1">
                      <label htmlFor="kw-share-slug" className="text-[var(--font-size-meta)] font-medium text-[var(--color-text-secondary)]">
                        自定义短名（留空生成随机密链）
                      </label>
                      <input
                        id="kw-share-slug"
                        type="text"
                        className="kw-input font-mono"
                        value={slug}
                        onChange={(e) => setSlug(e.target.value)}
                        placeholder="如 q3-report"
                      />
                    </div>
                    <div className="space-y-1">
                      <div className="flex items-center justify-between">
                        <label htmlFor="kw-share-pass" className="text-[var(--font-size-meta)] font-medium text-[var(--color-text-secondary)]">
                          访问口令（可选）
                        </label>
                        <button
                          type="button"
                          onClick={() => setPasscode('auto')}
                          className="text-xs font-medium text-[var(--color-accent-primary)]"
                        >
                          自动随机
                        </button>
                      </div>
                      <input
                        id="kw-share-pass"
                        type="text"
                        className="kw-input font-mono"
                        value={passcode}
                        onChange={(e) => setPasscode(e.target.value)}
                        placeholder="4-64 位或 auto"
                      />
                    </div>
                  </div>

                  <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                    <div className="space-y-1">
                      <label htmlFor="kw-share-name" className="text-[var(--font-size-meta)] font-medium text-[var(--color-text-secondary)]">
                        备注
                      </label>
                      <input
                        id="kw-share-name"
                        type="text"
                        className="kw-input"
                        value={name}
                        onChange={(e) => setName(e.target.value)}
                        placeholder="发给谁 / 标题（可选）"
                      />
                    </div>
                    <div className="space-y-1">
                      <label htmlFor="kw-share-max" className="text-[var(--font-size-meta)] font-medium text-[var(--color-text-secondary)]">
                        最多访问次数
                      </label>
                      <input
                        id="kw-share-max"
                        type="number"
                        min={0}
                        className="kw-input font-mono"
                        value={maxUses}
                        onChange={(e) => setMaxUses(e.target.value)}
                        placeholder="0 为不限，1 为阅后即焚"
                      />
                    </div>
                  </div>

                  {!hasDetectedPage && (
                    <div className="space-y-1">
                      <label htmlFor="kw-share-subpath" className="text-[var(--font-size-meta)] font-medium text-[var(--color-text-secondary)]">
                        限定子路径（留空分享整个应用）
                      </label>
                      <input
                        id="kw-share-subpath"
                        type="text"
                        className="kw-input font-mono"
                        value={customPath}
                        onChange={(e) => setCustomPath(e.target.value)}
                        placeholder="/报告目录/ 或 /报告.html"
                      />
                    </div>
                  )}

                  <div className="space-y-1.5">
                    <div className="text-[var(--font-size-meta)] font-medium text-[var(--color-text-secondary)]">
                      操作权限
                    </div>
                    <div className="kw-segmented grid w-full grid-cols-3">
                      {CAP_OPTIONS.map((opt) => (
                        <button
                          key={opt.value}
                          type="button"
                          data-active={capability === opt.value ? 'true' : 'false'}
                          onClick={() => {
                            triggerHaptic('selection');
                            setCapability(opt.value);
                          }}
                          className="kw-seg-btn w-full px-1 text-xs"
                        >
                          {opt.label}
                        </button>
                      ))}
                    </div>
                    <div className="px-0.5 text-xs text-[var(--color-text-muted)]">
                      {CAP_OPTIONS.find((c) => c.value === capability)?.desc}
                    </div>
                  </div>
                </div>
              </motion.div>
            )}
          </AnimatePresence>
        </div>

        {/* Link to Unified Share Management */}
        <button
          type="button"
          onClick={handleOpenUnifiedManager}
          className="flex h-10 w-full cursor-pointer items-center justify-between gap-2 rounded-[var(--radius-md)] border border-[var(--color-border-subtle)] bg-[var(--color-bg-surface)] px-3.5 text-left text-[var(--font-size-meta)] font-medium text-[var(--color-text-secondary)] transition-colors hover:bg-[var(--color-bg-canvas)] hover:text-[var(--color-text-primary)]"
        >
          <span className="flex min-w-0 items-center gap-2">
            <History className="h-3.5 w-3.5 shrink-0 text-[var(--color-text-muted)]" />
            <span className="truncate">管理全部分享 · 分享任意内网链接/本地文件</span>
          </span>
          <span className="flex shrink-0 items-center gap-1.5 text-xs text-[var(--color-text-muted)]">
            {otherSharesCount > 0 && (
              <span className="rounded-full bg-[var(--color-bg-subtle)] px-2 py-0.5 font-mono font-medium text-[var(--color-text-secondary)] tabular">
                另有 {otherSharesCount} 条
              </span>
            )}
            <ChevronRight className="h-3.5 w-3.5" />
          </span>
        </button>
      </div>
    </GlassSheet>
  );
}

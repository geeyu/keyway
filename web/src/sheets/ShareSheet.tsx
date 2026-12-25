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
  Share,
  Trash2
} from 'lucide-react';
import { AnimatePresence, motion } from 'motion/react';
import { toast } from 'sonner';
import { GlassSheet } from '../components/GlassSheet';
import { ServiceAvatar } from '../components/ServiceAvatar';
import { Switch } from '../components/Switch';
import { api, copyText, fmtTime } from '../lib/api';
import { triggerHaptic } from '../lib/haptics';
import { useKeyway } from '../lib/store';
import type { Service, ShareLink } from '../lib/types';

const TTL_PRESETS = [
  { label: '15 分', val: 15 },
  { label: '1 小时', val: 60 },
  { label: '6 小时', val: 360 },
  { label: '24 小时', val: 1440 },
  { label: '7 天', val: 10080 }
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
  const [ttl, setTtl] = useState(60);
  const [moreOpen, setMoreOpen] = useState(false);
  const [name, setName] = useState('');
  const [maxUses, setMaxUses] = useState('');
  const [appShell, setAppShell] = useState(false);
  const [allowWS, setAllowWS] = useState(true);
  const [creating, setCreating] = useState(false);
  const [createdURL, setCreatedURL] = useState('');
  const [createdScope, setCreatedScope] = useState('');
  const [shares, setShares] = useState<ShareLink[]>([]);
  const [sharesLoading, setSharesLoading] = useState(false);

  const loadShares = async (svcId: string) => {
    setSharesLoading(true);
    try {
      const data = await api<{ shares?: ShareLink[] }>(`/api/shares?service_id=${encodeURIComponent(svcId)}`);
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
    setScopeMode(hasPage ? 'page' : 'service');
    setCustomPath(hasPage ? shareContext!.targetPath : '');
    setTtl(60);
    setMoreOpen(false);
    setName('');
    setMaxUses('');
    setAppShell(false);
    setAllowWS(shareSvc.websocket !== false);
    setCreatedURL('');
    setCreatedScope('');
    void loadShares(shareSvc.id);
  }, [shareSvc, shareContext]);

  const lastRef = useRef<Service | null>(null);
  if (shareSvc) lastRef.current = shareSvc;
  const svc = shareSvc || lastRef.current;

  const hasDetectedPage = Boolean(shareContext?.targetPath);
  const effectiveTargetPath = hasDetectedPage
    ? scopeMode === 'page'
      ? (shareContext?.targetPath || '').trim()
      : ''
    : customPath.trim();
  const isPageScoped = Boolean(effectiveTargetPath);

  // Only show shares matching THIS exact target (whole app or exact subpage).
  // All other share history lives in the dedicated unified SharesManagerSheet.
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
    const maxN = Math.max(0, Number(maxUses) || 0);
    if (name.trim()) parts.push('已设备注');
    parts.push(maxN > 0 ? `限 ${maxN} 次` : '不限次数');
    if (!hasDetectedPage && customPath.trim()) parts.push('已限定子路径');
    if (!isPageScoped && appShell) parts.push('含 App 外壳');
    if (!allowWS) parts.push('仅 HTTP');
    return parts.join(' · ');
  }, [name, maxUses, hasDetectedPage, customPath, isPageScoped, appShell, allowWS]);

  const canNativeShare = typeof navigator !== 'undefined' && typeof navigator.share === 'function';

  const handleCreate = async () => {
    if (!svc) return;
    setCreating(true);
    try {
      const effectiveName =
        name.trim() || (isPageScoped && shareContext?.pageTitle ? shareContext.pageTitle : '');
      const data = await api<{ share_url: string }>('/api/shares', {
        method: 'POST',
        body: {
          service_id: svc.id,
          name: effectiveName,
          target_path: effectiveTargetPath,
          ttl_minutes: ttl,
          max_uses: Math.max(0, Number(maxUses) || 0),
          allow_ws: allowWS
        }
      });
      const finalURL = data.share_url + (appShell && !isPageScoped ? '?app=1' : '');
      setCreatedURL(finalURL);
      setCreatedScope(effectiveTargetPath);
      setName('');
      await copyText(finalURL, isPageScoped ? '已生成并复制当前页分享链接' : '已生成并复制临时分享链接');
      void loadShares(svc.id);
    } catch (err: any) {
      toast.error(err.message || '生成失败');
    } finally {
      setCreating(false);
    }
  };

  const handleNativeShare = async () => {
    if (!createdURL || !svc || !canNativeShare) return;
    try {
      const title =
        createdScope && shareContext?.pageTitle ? shareContext.pageTitle : svc.name;
      await navigator.share({ title, url: createdURL });
    } catch {
      // User dismissed OS share sheet
    }
  };

  const handleRevoke = async (id: string) => {
    try {
      await api(`/api/shares/${encodeURIComponent(id)}`, { method: 'DELETE' });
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
            : '临时分享'
      }
      subtitle={
        isPageScoped
          ? '访客打开直达此页，无权访问列表或其他报告'
          : '访客仅可访问该应用，无法进入网关控制台'
      }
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
            : createdURL
              ? '再生成一个并复制'
              : isPageScoped
                ? '生成当前页分享链接并复制'
                : '一键生成并复制链接'}
        </button>
      }
    >
      <div className="space-y-4">
        {/* Generated Link Highlight Card */}
        {createdURL && (
          <div className="space-y-2.5 rounded-[var(--radius-md)] border border-emerald-600/25 bg-[var(--color-accent-ok-soft)] p-3.5">
            <div className="flex items-center gap-1.5 text-[var(--font-size-meta)] font-semibold text-[var(--color-accent-ok)]">
              <Check className="h-4 w-4 shrink-0" />
              <span>
                {createdScope
                  ? '单页分享链接已复制，访客打开将直达该页面'
                  : '链接已复制到剪贴板，可直接发送'}
              </span>
            </div>
            <code className="block break-all rounded-[var(--radius-sm)] border border-[var(--color-border-subtle)] bg-[var(--color-bg-surface)] px-3 py-2 font-mono text-xs text-[var(--color-text-primary)]">
              {createdURL}
            </code>
            <div className="flex items-center gap-2">
              <button
                type="button"
                onClick={() => void copyText(createdURL, '已再次复制链接')}
                className="kw-btn-primary h-9 flex-1 rounded-full text-[var(--font-size-meta)]"
              >
                <Copy className="h-3.5 w-3.5" />
                <span>复制链接</span>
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

        {/* Scope Selector (shown automatically whenever user is viewing a specific subpage) */}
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
                  setCreatedURL('');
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
                  setCreatedURL('');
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

        {/* Focused Exact-Target Share Check (answers "has THIS link been shared before?") */}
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
                    ? `此页面已分享过（${matchingShares.length} 条有效）`
                    : `此应用整站已分享过（${matchingShares.length} 条有效）`}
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
                      {s.name || (isPageScoped ? '当前页临时分享' : '整站临时分享')}
                    </div>
                    <div className="mt-0.5 font-mono text-xs text-[var(--color-text-muted)] tabular">
                      已用 {s.used_count}
                      {s.max_uses > 0 ? `/${s.max_uses}` : ''} 次 · 截止 {fmtTime(s.expires_at)}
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
            <div className="border-t border-amber-600/15 px-3.5 py-2 text-xs text-[var(--color-text-secondary)]">
              旧链接仅在创建当次显示；如需替换可直接吊销后重新生成。
            </div>
          </div>
        ) : (
          <div className="flex items-center justify-between gap-2 rounded-[var(--radius-md)] border border-[var(--color-border-subtle)] bg-[var(--color-bg-canvas)] px-3.5 py-2.5">
            <span className="flex min-w-0 items-center gap-2 text-xs font-medium text-[var(--color-text-secondary)]">
              <span className="h-2 w-2 shrink-0 rounded-full bg-emerald-600" />
              <span className="truncate">
                {isPageScoped ? '此页面当前尚未分享过' : '此应用整站当前尚未分享过'}
              </span>
            </span>
          </div>
        )}

        {/* 1-Row Liquid Glass Duration Selector */}
        <div className="space-y-2">
          <div className="px-0.5 text-[var(--font-size-meta)] font-medium text-[var(--color-text-primary)]">
            有效期
          </div>
          <div className="kw-segmented grid w-full grid-cols-5">
            {TTL_PRESETS.map((p) => {
              const active = ttl === p.val;
              return (
                <button
                  key={p.val}
                  type="button"
                  data-active={active ? 'true' : 'false'}
                  onClick={() => {
                    triggerHaptic('selection');
                    setTtl(p.val);
                  }}
                  className="kw-seg-btn w-full px-1 text-xs"
                >
                  {p.label}
                </button>
              );
            })}
          </div>
        </div>

        {/* Progressive Optional Restrictions with Live Summary */}
        <div className="overflow-hidden rounded-[var(--radius-md)] border border-[var(--color-border-subtle)] bg-[var(--color-bg-surface)]">
          <button
            type="button"
            onClick={() => setMoreOpen((v) => !v)}
            className="flex h-11 w-full cursor-pointer items-center justify-between gap-2 px-4 text-left transition-colors hover:bg-[var(--color-bg-canvas)]"
          >
            <span className="shrink-0 text-[var(--font-size-meta)] font-medium text-[var(--color-text-primary)]">
              高级选项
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
                      <label
                        htmlFor="kw-share-name"
                        className="text-[var(--font-size-meta)] font-medium text-[var(--color-text-secondary)]"
                      >
                        备注
                      </label>
                      <input
                        id="kw-share-name"
                        type="text"
                        className="kw-input"
                        value={name}
                        onChange={(e) => setName(e.target.value)}
                        placeholder={
                          isPageScoped && shareContext?.pageTitle
                            ? shareContext.pageTitle
                            : '发给谁（可选）'
                        }
                      />
                    </div>
                    <div className="space-y-1">
                      <label
                        htmlFor="kw-share-max"
                        className="text-[var(--font-size-meta)] font-medium text-[var(--color-text-secondary)]"
                      >
                        最多访问次数
                      </label>
                      <input
                        id="kw-share-max"
                        type="number"
                        min={0}
                        className="kw-input font-mono"
                        value={maxUses}
                        onChange={(e) => setMaxUses(e.target.value)}
                        placeholder="0 为不限"
                      />
                    </div>
                  </div>
                  {!hasDetectedPage && (
                    <div className="space-y-1">
                      <label
                        htmlFor="kw-share-subpath"
                        className="text-[var(--font-size-meta)] font-medium text-[var(--color-text-secondary)]"
                      >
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
                  <div className="divide-y divide-[var(--color-border-subtle)] overflow-hidden rounded-[var(--radius-sm)] border border-[var(--color-border-subtle)] bg-[var(--color-bg-canvas)]">
                    {!isPageScoped && (
                      <div className="flex items-center justify-between gap-3 px-3.5 py-2.5">
                        <div className="min-w-0">
                          <div className="text-[var(--font-size-meta)] font-medium text-[var(--color-text-primary)]">
                            附加全屏 App 外壳
                          </div>
                          <div className="text-xs text-[var(--color-text-secondary)]">
                            默认关闭，向访客直开纯净页面
                          </div>
                        </div>
                        <Switch
                          checked={appShell}
                          onChange={() => setAppShell((v) => !v)}
                          ariaLabel="附加全屏 App 外壳"
                        />
                      </div>
                    )}
                    <div className="flex items-center justify-between gap-3 px-3.5 py-2.5">
                      <div className="min-w-0">
                        <div className="text-[var(--font-size-meta)] font-medium text-[var(--color-text-primary)]">
                          允许 WebSocket
                        </div>
                        <div className="text-xs text-[var(--color-text-secondary)]">
                          实时对话 / 终端 / 热更新
                        </div>
                      </div>
                      <Switch
                        checked={allowWS}
                        onChange={() => setAllowWS((v) => !v)}
                        ariaLabel="允许 WebSocket"
                      />
                    </div>
                  </div>
                </div>
              </motion.div>
            )}
          </AnimatePresence>
        </div>

        {/* Quiet Single-Line Link to Dedicated Unified Share Management */}
        <button
          type="button"
          onClick={handleOpenUnifiedManager}
          className="flex h-10 w-full cursor-pointer items-center justify-between gap-2 rounded-[var(--radius-md)] border border-[var(--color-border-subtle)] bg-[var(--color-bg-surface)] px-3.5 text-left text-[var(--font-size-meta)] font-medium text-[var(--color-text-secondary)] transition-colors hover:bg-[var(--color-bg-canvas)] hover:text-[var(--color-text-primary)]"
        >
          <span className="flex min-w-0 items-center gap-2">
            <History className="h-3.5 w-3.5 shrink-0 text-[var(--color-text-muted)]" />
            <span className="truncate">管理全部临时分享</span>
          </span>
          <span className="flex shrink-0 items-center gap-1.5 text-xs text-[var(--color-text-muted)]">
            {otherSharesCount > 0 && (
              <span className="rounded-full bg-[var(--color-bg-subtle)] px-2 py-0.5 font-mono font-medium text-[var(--color-text-secondary)] tabular">
                本应用另有 {otherSharesCount} 条
              </span>
            )}
            <ChevronRight className="h-3.5 w-3.5" />
          </span>
        </button>
      </div>
    </GlassSheet>
  );
}

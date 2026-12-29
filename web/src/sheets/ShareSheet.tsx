import { useEffect, useMemo, useRef, useState } from 'react';
import {
  Check,
  ChevronDown,
  ChevronRight,
  Clock,
  Copy,
  ExternalLink,
  FileText,
  Folder,
  Globe,
  History,
  Link2,
  Lock,
  Plus,
  QrCode,
  Share,
  Share2,
  Shield,
  Trash2,
  Wifi
} from 'lucide-react';
import { AnimatePresence, motion } from 'motion/react';
import { toast } from 'sonner';
import { GlassSheet } from '../components/GlassSheet';
import { SelectMenu } from '../components/SelectMenu';
import { ServiceAvatar } from '../components/ServiceAvatar';
import { api, copyText, fmtTime, lanOrigin, publicOrigin, serviceAccessMode } from '../lib/api';
import { triggerHaptic } from '../lib/haptics';
import { useKeyway } from '../lib/store';
import type {
  Service,
  ShareCapability,
  ShareLink,
  ShareNetwork,
  ShareTargetType
} from '../lib/types';

type DurationChoice = '60' | '1440' | '10080' | '43200' | 'permanent' | 'custom';
type CustomUnit = 'minutes' | 'hours' | 'days';

const DURATION_OPTIONS: Array<{ key: DurationChoice; label: string; minutes: number }> = [
  { key: '60', label: '1 小时', minutes: 60 },
  { key: '1440', label: '24 小时', minutes: 1440 },
  { key: '10080', label: '7 天', minutes: 10080 },
  { key: '43200', label: '30 天', minutes: 43200 },
  { key: 'permanent', label: '永久', minutes: 0 },
  { key: 'custom', label: '自定义', minutes: 0 }
];

const CAP_OPTIONS: Array<{ value: ShareCapability; label: string; desc: string }> = [
  { value: 'readonly', label: '只读浏览', desc: '仅 GET/HEAD，拦截写操作与 WS（默认最安全）' },
  { value: 'interactive', label: '可交互写', desc: '放行 POST/PUT/DELETE 表单与 API' },
  { value: 'realtime', label: '全功能 + WS', desc: '放行全部 HTTP 方法与 WebSocket' }
];

function generateReadablePasscode(length = 6): string {
  const alphabet = '23456789ABCDEFGHJKLMNPQRSTUVWXYZ';
  const bytes = new Uint8Array(length);
  if (typeof crypto !== 'undefined' && crypto.getRandomValues) {
    crypto.getRandomValues(bytes);
  } else {
    for (let i = 0; i < length; i++) bytes[i] = Math.floor(Math.random() * 256);
  }
  let out = '';
  for (let i = 0; i < length; i++) {
    out += alphabet[bytes[i] % alphabet.length];
  }
  return out;
}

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

/**
 * Unified Keyway v2 Share Creator Sheet (tall & narrow centered dialog on desktop, native sheet on mobile).
 * Cleanly separates Form State vs Created Result State so the sole cobalt CTA never competes with old inputs.
 */
export function ShareSheet() {
  const {
    services,
    settings,
    shareCreatorState,
    closeShareCreator,
    openSharesManager,
    bumpSharesRevision,
    setActiveSharesCount
  } = useKeyway();

  const { open, preset } = shareCreatorState;
  const isContextualService = Boolean(preset?.service && !preset?.targetURL);

  const [targetType, setTargetType] = useState<ShareTargetType>('upstream');
  const [selectedServiceId, setSelectedServiceId] = useState('');
  const [scopeMode, setScopeMode] = useState<'page' | 'service'>('service');
  const [customPath, setCustomPath] = useState('');
  const [targetURL, setTargetURL] = useState('');

  const [network, setNetwork] = useState<ShareNetwork>('public');
  const [durationChoice, setDurationChoice] = useState<DurationChoice>('10080');
  const [customDurationVal, setCustomDurationVal] = useState('3');
  const [customDurationUnit, setCustomDurationUnit] = useState<CustomUnit>('days');

  const [capability, setCapability] = useState<ShareCapability>('readonly');
  const [moreOpen, setMoreOpen] = useState(false);
  const [name, setName] = useState('');
  const [slug, setSlug] = useState('');
  const [passcode, setPasscode] = useState('');
  const [maxUses, setMaxUses] = useState('');
  const [errMsg, setErrMsg] = useState('');
  const [creating, setCreating] = useState(false);
  const [showQR, setShowQR] = useState(true);
  const [createdResult, setCreatedResult] = useState<{
    share_url: string;
    public_url?: string;
    lan_url?: string;
    passcode?: string;
    network: ShareNetwork;
    scope: string;
    ttlLabel: string;
  } | null>(null);
  const [shares, setShares] = useState<ShareLink[]>([]);
  const [sharesLoading, setSharesLoading] = useState(false);

  const lastSvcRef = useRef<Service | null>(null);
  const advancedSectionRef = useRef<HTMLDivElement | null>(null);

  const activeSvc = useMemo(() => {
    if (preset?.service && isContextualService) return preset.service;
    return services.find((s) => s.id === selectedServiceId) || null;
  }, [preset?.service, isContextualService, services, selectedServiceId]);

  if (activeSvc) lastSvcRef.current = activeSvc;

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

  const syncGlobalShareCount = async () => {
    try {
      const data = await api<{ shares?: ShareLink[] }>('/_/api/shares');
      const list = data.shares || [];
      setActiveSharesCount(list.filter((s) => !(s.max_uses > 0 && s.used_count >= s.max_uses)).length);
    } catch {
      // non-fatal
    }
  };

  useEffect(() => {
    if (!open) return;
    const initialType: ShareTargetType = preset?.targetType
      ? preset.targetType
      : preset?.service
        ? 'service'
        : 'upstream';
    const initialSvc = preset?.service || (initialType === 'service' ? services[0] || null : null);
    const hasPage = Boolean(preset?.context?.targetPath);
    const isLanOnly = initialSvc ? serviceAccessMode(initialSvc) === 'lan_only' : false;

    setTargetType(initialType);
    setSelectedServiceId(initialSvc?.id || services[0]?.id || '');
    setScopeMode(hasPage ? 'page' : 'service');
    setCustomPath(hasPage ? preset!.context!.targetPath : '');
    setTargetURL(preset?.targetURL || '');
    setNetwork(preset?.network || (isLanOnly ? 'lan' : 'public'));
    setDurationChoice('10080');
    setCustomDurationVal('3');
    setCustomDurationUnit('days');
    setCapability(preset?.capability || 'readonly');
    setMoreOpen(false);
    setName(preset?.name || '');
    setSlug(preset?.slug || '');
    setPasscode('');
    setMaxUses('');
    setErrMsg('');
    setShowQR(true);
    setCreatedResult(null);

    if (initialType === 'service' && initialSvc) {
      void loadShares(initialSvc.id);
    } else {
      setShares([]);
    }
  }, [open, preset]);

  useEffect(() => {
    if (!open || targetType !== 'service' || !activeSvc) return;
    if (serviceAccessMode(activeSvc) === 'lan_only' && network !== 'lan') {
      setNetwork('lan');
    }
    if (!isContextualService) {
      void loadShares(activeSvc.id);
    }
  }, [open, targetType, activeSvc?.id]);

  // Smoothly scroll newly expanded advanced options into view so bottom fields are never clipped
  useEffect(() => {
    if (!moreOpen) return;
    const id = window.setTimeout(() => {
      advancedSectionRef.current?.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
    }, 180);
    return () => window.clearTimeout(id);
  }, [moreOpen]);

  const isLanOnlySvc = targetType === 'service' && Boolean(activeSvc) && serviceAccessMode(activeSvc) === 'lan_only';
  const shareContext = preset?.context || null;
  const hasDetectedPage = targetType === 'service' && isContextualService && Boolean(shareContext?.targetPath);
  const effectiveTargetPath = hasDetectedPage
    ? scopeMode === 'page'
      ? (shareContext?.targetPath || '').trim()
      : ''
    : customPath.trim();
  const isPageScoped = targetType === 'service' && Boolean(effectiveTargetPath);

  const { matchingShares, otherSharesCount } = useMemo(() => {
    if (targetType !== 'service') return { matchingShares: [], otherSharesCount: 0 };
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
  }, [targetType, shares, effectiveTargetPath]);

  const effectiveTTL = useMemo(() => {
    if (durationChoice === 'permanent') {
      return { permanent: true, ttlMinutes: 0, valid: true, label: '永久有效' };
    }
    if (durationChoice === 'custom') {
      const n = Math.floor(Number(customDurationVal) || 0);
      if (n <= 0) {
        return { permanent: false, ttlMinutes: 0, valid: false, label: '请填写正整数时长' };
      }
      const mult = customDurationUnit === 'days' ? 1440 : customDurationUnit === 'hours' ? 60 : 1;
      const mins = n * mult;
      const unitLabel = customDurationUnit === 'days' ? '天' : customDurationUnit === 'hours' ? '小时' : '分钟';
      return { permanent: false, ttlMinutes: mins, valid: mins >= 1 && mins <= 5256000, label: `${n} ${unitLabel}` };
    }
    const found = DURATION_OPTIONS.find((d) => d.key === durationChoice);
    return {
      permanent: false,
      ttlMinutes: found?.minutes || 10080,
      valid: true,
      label: found?.label || '7 天'
    };
  }, [durationChoice, customDurationVal, customDurationUnit]);

  const previewOrigin = useMemo(() => {
    const effNet = isLanOnlySvc ? 'lan' : network;
    if (effNet === 'lan') {
      return (lanOrigin(settings) || window.location.origin).replace(/\/+$/, '');
    }
    return publicOrigin(settings).replace(/\/+$/, '');
  }, [isLanOnlySvc, network, settings]);

  const cleanSlugPreview = slug.trim().replace(/^\/+|\/+$/g, '');
  const previewShareURL = `${previewOrigin}/s/${cleanSlugPreview || 'kws_••••'}/`;

  const advancedSummary = useMemo(() => {
    const parts: string[] = [];
    if (cleanSlugPreview) parts.push(`/s/${cleanSlugPreview}/`);
    if (passcode.trim()) parts.push('已设口令');
    const maxN = Math.max(0, Number(maxUses) || 0);
    if (maxN > 0) parts.push(`限 ${maxN} 次`);
    const effCap = targetType === 'static' ? 'readonly' : capability;
    const capLabel = CAP_OPTIONS.find((c) => c.value === effCap)?.label || '只读浏览';
    parts.push(capLabel);
    return parts.join(' · ');
  }, [cleanSlugPreview, passcode, maxUses, capability, targetType]);

  const serviceOptions = useMemo(
    () =>
      services.map((s) => ({
        value: s.id,
        label: s.name,
        hint: `/p${s.path}/`
      })),
    [services]
  );

  const canNativeShare = typeof navigator !== 'undefined' && typeof navigator.share === 'function';

  const handleCreate = async () => {
    setErrMsg('');
    if (!effectiveTTL.valid) {
      setErrMsg('自定义有效期需填写大于 0 的整数（最长支持 10 年）');
      return;
    }

    const body: Record<string, unknown> = {
      target_type: targetType,
      name: name.trim(),
      slug: cleanSlugPreview,
      network: isLanOnlySvc ? 'lan' : network,
      capability: targetType === 'static' ? 'readonly' : capability,
      passcode: passcode.trim(),
      max_uses: Math.max(0, Number(maxUses) || 0),
      ttl_minutes: effectiveTTL.permanent ? 0 : effectiveTTL.ttlMinutes,
      permanent: effectiveTTL.permanent
    };

    if (targetType === 'service') {
      if (!activeSvc) {
        setErrMsg('请先选择要分享的应用服务');
        return;
      }
      body.service_id = activeSvc.id;
      body.target_path = effectiveTargetPath;
      if (!body.name && isPageScoped && shareContext?.pageTitle) {
        body.name = shareContext.pageTitle;
      }
    } else {
      const raw = targetURL.trim();
      if (!raw) {
        setErrMsg(
          targetType === 'static'
            ? '请填写服务器本地文件或目录绝对路径，例如 /var/www/reports/'
            : '请填写内网目标 URL，例如 http://127.0.0.1:8899/report/'
        );
        return;
      }
      body.target_url = raw;
    }

    setCreating(true);
    try {
      const data = await api<{
        share_url: string;
        public_url?: string;
        lan_url?: string;
        passcode?: string;
      }>('/_/api/shares', { method: 'POST', body });

      const shownPasscode =
        data.passcode ||
        (passcode.trim() && passcode.trim().toLowerCase() !== 'auto' ? passcode.trim() : undefined);

      setCreatedResult({
        share_url: data.share_url,
        public_url: data.public_url,
        lan_url: data.lan_url,
        passcode: shownPasscode,
        network: isLanOnlySvc ? 'lan' : network,
        scope: effectiveTargetPath,
        ttlLabel: effectiveTTL.label
      });
      setShowQR(true);
      setName('');
      setSlug('');
      setPasscode('');

      // Copy silently to clipboard without firing a duplicate Toast over the dedicated result dialog
      const copyPayload = shownPasscode
        ? `${data.share_url}\n访问口令：${shownPasscode}`
        : data.share_url;
      try {
        if (navigator.clipboard && navigator.clipboard.writeText) {
          await navigator.clipboard.writeText(copyPayload);
        }
      } catch {
        // user can click the prominent primary copy CTA in the result view
      }

      bumpSharesRevision();
      void syncGlobalShareCount();
      if (targetType === 'service' && activeSvc) {
        void loadShares(activeSvc.id);
      }
    } catch (err: any) {
      setErrMsg(err?.message || '生成分享失败');
    } finally {
      setCreating(false);
    }
  };

  const handleNativeShare = async () => {
    if (!createdResult?.share_url || !canNativeShare) return;
    try {
      const title =
        createdResult.scope && shareContext?.pageTitle
          ? shareContext.pageTitle
          : activeSvc?.name || 'Keyway 分享';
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
      bumpSharesRevision();
      void syncGlobalShareCount();
      if (activeSvc) void loadShares(activeSvc.id);
    } catch (err: any) {
      toast.error(err?.message || '吊销失败');
    }
  };

  const handleOpenCenter = () => {
    triggerHaptic('selection');
    const svcId = isContextualService ? activeSvc?.id : undefined;
    closeShareCreator();
    window.setTimeout(() => openSharesManager(svcId), 60);
  };

  const headerTitle = createdResult
    ? '分享链接已创建'
    : isContextualService
      ? isPageScoped
        ? '分享当前页面'
        : activeSvc
          ? `分享「${activeSvc.name}」`
          : '对外分享'
      : '新建对外分享';

  const headerSubtitle = createdResult
    ? createdResult.network === 'lan'
      ? `仅限内网访问 · 有效期 ${createdResult.ttlLabel}`
      : `已自动复制，可直接发给访客 · 有效期 ${createdResult.ttlLabel}`
    : '通过 /s/<key>/ 独立代理直出，不暴露内部路径';

  return (
    <GlassSheet
      open={open}
      onOpenChange={(v) => {
        if (!v) closeShareCreator();
      }}
      lead={
        !createdResult && isContextualService && (activeSvc || lastSvcRef.current) ? (
          <ServiceAvatar svc={(activeSvc || lastSvcRef.current)!} size="sm" />
        ) : undefined
      }
      title={headerTitle}
      subtitle={headerSubtitle}
      maxWidthClass="max-w-[var(--kw-modal-w-md)]"
      footer={
        createdResult ? (
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={() => {
                triggerHaptic('selection');
                setCreatedResult(null);
              }}
              className="kw-btn-sec h-11 rounded-full px-4 text-sm"
            >
              <Plus className="h-4 w-4" />
              <span>继续新建</span>
            </button>
            <button
              type="button"
              onClick={() =>
                void copyText(
                  createdResult.passcode
                    ? `${createdResult.share_url}\n访问口令：${createdResult.passcode}`
                    : createdResult.share_url,
                  createdResult.passcode ? '已复制链接与口令' : '已复制分享链接'
                )
              }
              className="kw-btn-primary h-11 flex-1 rounded-full text-sm"
            >
              <Copy className="h-4 w-4" />
              <span>{createdResult.passcode ? '复制链接+口令' : '复制分享链接'}</span>
            </button>
          </div>
        ) : (
          <button
            type="button"
            disabled={creating}
            onClick={() => void handleCreate()}
            className="kw-btn-primary h-11 w-full rounded-full text-sm"
          >
            {creating ? '正在生成…' : '生成分享链接并复制'}
          </button>
        )
      }
    >
      {createdResult ? (
        /* Dedicated Created Result State (Zero competing form, zero dual primary buttons) */
        <div className="space-y-4">
          <div className="space-y-3 rounded-[var(--radius-md)] border border-emerald-600/25 bg-[var(--color-accent-ok-soft)] p-4">
            <div className="flex items-center justify-between gap-2">
              <span className="inline-flex items-center gap-1.5 kw-text-meta font-semibold text-[var(--color-accent-ok)]">
                <Check className="h-4 w-4 shrink-0" />
                <span>
                  {createdResult.network === 'lan'
                    ? '仅内网链接已就绪并复制到剪贴板'
                    : '分享链接已就绪并复制到剪贴板'}
                </span>
              </span>
              <button
                type="button"
                onClick={() => setShowQR((v) => !v)}
                className="inline-flex h-7 shrink-0 cursor-pointer items-center gap-1 rounded-full bg-[var(--color-bg-surface)] px-2.5 text-xs font-medium text-[var(--color-text-primary)] shadow-[var(--shadow-sm)]"
              >
                <QrCode className="h-3.5 w-3.5" />
                <span>{showQR ? '收起二维码' : '展开二维码'}</span>
              </button>
            </div>

            <code className="block break-all rounded-[var(--radius-sm)] bg-[var(--color-bg-surface)] px-3 py-2 font-mono text-xs text-[var(--color-text-primary)]">
              {createdResult.share_url}
            </code>

            {showQR && (
              <div className="flex flex-col items-center gap-2 rounded-[var(--radius-sm)] bg-[var(--color-bg-surface)] p-3.5">
                <img
                  src={`/_/api/system/qr?url=${encodeURIComponent(createdResult.share_url)}`}
                  alt="新生成的分享二维码"
                  width={168}
                  height={168}
                  className="h-42 w-42 rounded-[var(--radius-xs)] bg-white"
                />
                <span className="text-xs text-[var(--color-text-secondary)]">
                  {createdResult.network === 'lan'
                    ? '二维码对应上方内网链接（需同局域网扫码）'
                    : '二维码对应上方主分享链接，手机扫码直达'}
                </span>
              </div>
            )}

            {createdResult.lan_url && createdResult.lan_url !== createdResult.share_url && (
              <div className="flex items-center justify-between gap-2 rounded-[var(--radius-sm)] bg-[var(--color-bg-surface)] px-3 py-2 text-xs">
                <span className="truncate font-mono text-[var(--color-text-secondary)]">
                  内网备链：{createdResult.lan_url}
                </span>
                <button
                  type="button"
                  onClick={() => void copyText(createdResult.lan_url!, '已复制内网分享链接')}
                  className="shrink-0 cursor-pointer font-medium text-[var(--color-accent-primary)]"
                >
                  复制
                </button>
              </div>
            )}

            {createdResult.passcode && (
              <div className="flex items-center justify-between gap-2 rounded-[var(--radius-sm)] bg-[var(--color-bg-surface)] px-3 py-2 text-xs">
                <span className="flex items-center gap-1.5 font-medium text-[var(--color-text-primary)]">
                  <Lock className="h-3.5 w-3.5 text-[var(--color-accent-warn)]" />
                  <span>访问口令：</span>
                  <code className="font-mono text-sm font-bold tracking-wider">{createdResult.passcode}</code>
                </span>
                <button
                  type="button"
                  onClick={() => void copyText(createdResult.passcode!, '已复制访问口令')}
                  className="shrink-0 cursor-pointer font-medium text-[var(--color-accent-primary)]"
                >
                  复制口令
                </button>
              </div>
            )}
          </div>

          <div className="flex items-center gap-2">
            <a
              href={createdResult.share_url}
              target="_blank"
              rel="noopener noreferrer"
              className="kw-btn-sec h-10 flex-1 rounded-full text-sm"
            >
              <ExternalLink className="h-4 w-4" />
              <span>新标签打开验证</span>
            </a>
            {canNativeShare && (
              <button
                type="button"
                onClick={() => void handleNativeShare()}
                className="kw-btn-sec h-10 rounded-full px-4 text-sm"
              >
                <Share className="h-4 w-4" />
                <span>系统分享</span>
              </button>
            )}
            <button
              type="button"
              onClick={closeShareCreator}
              className="kw-btn-ghost h-10 rounded-full px-3.5 text-sm"
            >
              完成
            </button>
          </div>
        </div>
      ) : (
        /* Creation Form State */
        <div className="space-y-4">
          {errMsg && (
            <div
              role="alert"
              className="rounded-[var(--radius-md)] border border-red-600/25 bg-[var(--color-accent-danger-soft)] px-3.5 py-2.5 kw-text-meta text-[var(--color-accent-danger)]"
            >
              {errMsg}
            </div>
          )}

          {/* Source Type Selector (Standalone Mode Only) */}
          {!isContextualService && (
            <div className="space-y-2.5">
              <div className="px-0.5 kw-text-meta font-medium text-[var(--color-text-primary)]">
                分享来源
              </div>
              <div className="kw-segmented grid w-full grid-cols-3">
                <button
                  type="button"
                  data-active={targetType === 'upstream' ? 'true' : 'false'}
                  onClick={() => {
                    triggerHaptic('selection');
                    setTargetType('upstream');
                    setErrMsg('');
                  }}
                  className="kw-seg-btn w-full px-1 text-xs"
                >
                  <Link2 className="h-3.5 w-3.5" />
                  <span>内网链接</span>
                </button>
                <button
                  type="button"
                  data-active={targetType === 'static' ? 'true' : 'false'}
                  onClick={() => {
                    triggerHaptic('selection');
                    setTargetType('static');
                    setErrMsg('');
                  }}
                  className="kw-seg-btn w-full px-1 text-xs"
                >
                  <Folder className="h-3.5 w-3.5" />
                  <span>本地文件</span>
                </button>
                <button
                  type="button"
                  disabled={services.length === 0}
                  data-active={targetType === 'service' ? 'true' : 'false'}
                  onClick={() => {
                    triggerHaptic('selection');
                    setTargetType('service');
                    if (!selectedServiceId && services[0]) setSelectedServiceId(services[0].id);
                    setErrMsg('');
                  }}
                  className="kw-seg-btn w-full px-1 text-xs disabled:opacity-45"
                >
                  <Share2 className="h-3.5 w-3.5" />
                  <span>已有应用</span>
                </button>
              </div>

              {targetType === 'service' ? (
                <div className="space-y-1.5">
                  <div className="px-0.5 text-xs font-medium text-[var(--color-text-secondary)]">
                    选择已挂载应用
                  </div>
                  <SelectMenu
                    value={selectedServiceId}
                    onChange={setSelectedServiceId}
                    options={serviceOptions}
                    ariaLabel="选择已挂载应用"
                    placeholder="选择目标应用"
                    size="md"
                    fullWidth
                  />
                </div>
              ) : (
                <div className="space-y-1.5">
                  <label
                    htmlFor="kw-share-target-url"
                    className="block px-0.5 text-xs font-medium text-[var(--color-text-secondary)]"
                  >
                    {targetType === 'static'
                      ? '服务器本地目录或文件绝对路径（自动只读托管）'
                      : '原始内网地址（独立代理，不污染应用列表）'}
                  </label>
                  <input
                    id="kw-share-target-url"
                    type="text"
                    autoCapitalize="none"
                    autoCorrect="off"
                    spellCheck={false}
                    className="kw-input font-mono"
                    value={targetURL}
                    onChange={(e) => {
                      setTargetURL(e.target.value);
                      setErrMsg('');
                    }}
                    placeholder={
                      targetType === 'static'
                        ? '/var/www/reports/'
                        : 'http://127.0.0.1:8899/report/'
                    }
                  />
                </div>
              )}
            </div>
          )}

          {/* Contextual Scope Selector (when launched from a running subpage inside Workspace) */}
          {hasDetectedPage && (
            <div className="space-y-2">
              <div className="px-0.5 kw-text-meta font-medium text-[var(--color-text-primary)]">
                分享范围
              </div>
              <div className="kw-segmented grid w-full grid-cols-2">
                <button
                  type="button"
                  data-active={scopeMode === 'page' ? 'true' : 'false'}
                  onClick={() => {
                    triggerHaptic('selection');
                    setScopeMode('page');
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
                  }}
                  className="kw-seg-btn w-full"
                >
                  <Globe className="h-3.5 w-3.5" />
                  <span>分享整个应用</span>
                </button>
              </div>
              {scopeMode === 'page' && (
                <div className="rounded-[var(--radius-sm)] bg-[var(--color-bg-subtle)] px-3.5 py-2.5">
                  {shareContext?.pageTitle && (
                    <div className="truncate kw-text-meta font-medium text-[var(--color-text-primary)]">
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

          {/* Live Share Route Preview Well */}
          <div className="rounded-[var(--radius-sm)] bg-[var(--color-bg-subtle)] px-3.5 py-2">
            <div className="flex items-center justify-between gap-2 text-xs text-[var(--color-text-secondary)]">
              <span>对外入口预览</span>
              <span className="font-mono font-medium tabular">{effectiveTTL.label}</span>
            </div>
            <div className="mt-0.5 truncate font-mono text-xs font-medium text-[var(--color-text-primary)]">
              {previewShareURL}
            </div>
          </div>

          {/* Network Scope Selector */}
          <div className="space-y-2">
            <div className="flex items-center justify-between px-0.5">
              <span className="kw-text-meta font-medium text-[var(--color-text-primary)]">
                网络范围
              </span>
              {isLanOnlySvc && (
                <span className="text-xs text-[var(--color-accent-ok)]">仅限内网服务已锁定内网分享</span>
              )}
            </div>
            <div className="kw-segmented grid w-full grid-cols-2">
              <button
                type="button"
                disabled={isLanOnlySvc}
                data-active={(isLanOnlySvc ? 'lan' : network) === 'public' ? 'true' : 'false'}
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
                data-active={(isLanOnlySvc ? 'lan' : network) === 'lan' ? 'true' : 'false'}
                onClick={() => {
                  triggerHaptic('selection');
                  setNetwork('lan');
                }}
                className="kw-seg-btn w-full"
              >
                <Wifi className="h-3.5 w-3.5" />
                <span>仅限内网</span>
              </button>
            </div>
          </div>

          {/* Flexible Duration Selector (Concentric 2x3 Grid on Mobile, Single Pill on sm+) */}
          <div className="space-y-2">
            <div className="px-0.5 kw-text-meta font-medium text-[var(--color-text-primary)]">
              有效期
            </div>
            <div className="kw-segmented-grid w-full grid-cols-3 sm:grid-cols-6">
              {DURATION_OPTIONS.map((opt) => (
                <button
                  key={opt.key}
                  type="button"
                  data-active={durationChoice === opt.key ? 'true' : 'false'}
                  onClick={() => {
                    triggerHaptic('selection');
                    setDurationChoice(opt.key);
                  }}
                  className="kw-seg-btn w-full px-1 text-xs"
                >
                  {opt.label}
                </button>
              ))}
            </div>

            {durationChoice === 'custom' && (
              <div className="flex items-center gap-2 pt-0.5">
                <label htmlFor="kw-share-custom-ttl" className="sr-only">
                  自定义有效时长数值
                </label>
                <input
                  id="kw-share-custom-ttl"
                  type="number"
                  min={1}
                  max={3650}
                  inputMode="numeric"
                  value={customDurationVal}
                  onChange={(e) => setCustomDurationVal(e.target.value)}
                  placeholder="时长"
                  className="kw-input w-24 shrink-0 font-mono tabular"
                />
                <div className="kw-segmented grid flex-1 grid-cols-3" role="group" aria-label="自定义时长单位">
                  {(
                    [
                      { key: 'minutes', label: '分钟' },
                      { key: 'hours', label: '小时' },
                      { key: 'days', label: '天' }
                    ] as const
                  ).map((u) => (
                    <button
                      key={u.key}
                      type="button"
                      data-ttl-unit={u.key}
                      data-active={customDurationUnit === u.key ? 'true' : 'false'}
                      onClick={() => {
                        triggerHaptic('selection');
                        setCustomDurationUnit(u.key);
                      }}
                      className="kw-seg-btn w-full px-1 text-xs"
                    >
                      {u.label}
                    </button>
                  ))}
                </div>
              </div>
            )}
          </div>

          {/* Focused Exact-Target Existing Share Status (Service Mode) */}
          {targetType === 'service' && (
            sharesLoading ? (
              <div className="flex items-center gap-2 rounded-[var(--radius-sm)] bg-[var(--color-bg-subtle)] px-3.5 py-2.5 text-xs text-[var(--color-text-muted)]">
                <Clock className="h-3.5 w-3.5 shrink-0" />
                <span>正在检查此目标的现有分享…</span>
              </div>
            ) : matchingShares.length > 0 ? (
              <div className="overflow-hidden rounded-[var(--radius-md)] border border-amber-600/25 bg-[var(--color-accent-warn-soft)]">
                <div className="flex items-center gap-2 px-3.5 py-2.5 kw-text-meta font-semibold text-[var(--color-accent-warn)]">
                  <span className="h-2 w-2 shrink-0 rounded-full bg-amber-600" />
                  <span>
                    {isPageScoped
                      ? `此页面已有 ${matchingShares.length} 条有效分享`
                      : `此应用已有 ${matchingShares.length} 条整站分享`}
                  </span>
                </div>
                <div className="divide-y divide-amber-600/15 border-t border-amber-600/15 bg-[var(--color-bg-surface)]">
                  {matchingShares.map((s) => (
                    <div key={s.id} className="flex items-center justify-between gap-3 px-3.5 py-2.5">
                      <div className="min-w-0">
                        <div className="truncate kw-text-meta font-medium text-[var(--color-text-primary)]">
                          {s.name || (s.slug ? `/s/${s.slug}/` : '随机密链')}
                        </div>
                        <div className="mt-0.5 font-mono text-xs text-[var(--color-text-muted)] tabular">
                          {s.network === 'lan' ? '仅限内网' : '公网'} · {s.has_passcode ? '口令' : s.slug ? '短链' : '密链'} ·{' '}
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
            ) : null
          )}

          {/* Progressive Security & Custom Options */}
          <div
            ref={advancedSectionRef}
            className="overflow-hidden rounded-[var(--radius-md)] border border-[var(--color-border-subtle)] bg-[var(--color-bg-surface)]"
          >
            <button
              type="button"
              onClick={() => setMoreOpen((v) => !v)}
              className="flex h-11 w-full cursor-pointer items-center justify-between gap-2 px-4 text-left transition-colors hover:bg-[var(--color-bg-canvas)]"
            >
              <span className="flex shrink-0 items-center gap-1.5 kw-text-meta font-medium text-[var(--color-text-primary)]">
                <Shield className="h-3.5 w-3.5 text-[var(--color-text-secondary)]" />
                <span>口令 · 短名 · 权限</span>
              </span>
              <span className="flex min-w-0 items-center gap-1.5 text-xs text-[var(--color-text-secondary)]">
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
                        <label htmlFor="kw-share-slug" className="kw-text-meta font-medium text-[var(--color-text-secondary)]">
                          自定义短名（留空随机）
                        </label>
                        <input
                          id="kw-share-slug"
                          type="text"
                          autoCapitalize="none"
                          spellCheck={false}
                          className="kw-input font-mono"
                          value={slug}
                          onChange={(e) => setSlug(e.target.value)}
                          placeholder="如 q3-report"
                        />
                      </div>
                      <div className="space-y-1">
                        <div className="flex items-center justify-between">
                          <label htmlFor="kw-share-pass" className="kw-text-meta font-medium text-[var(--color-text-secondary)]">
                            访问口令（可选）
                          </label>
                          <button
                            type="button"
                            onClick={() => {
                              triggerHaptic('selection');
                              setPasscode(generateReadablePasscode(6));
                            }}
                            className="cursor-pointer text-xs font-medium text-[var(--color-accent-primary)] hover:underline"
                          >
                            随机生成
                          </button>
                        </div>
                        <input
                          id="kw-share-pass"
                          type="text"
                          autoCapitalize="none"
                          spellCheck={false}
                          className="kw-input font-mono"
                          value={passcode}
                          onChange={(e) => setPasscode(e.target.value)}
                          placeholder="4–64 位（留空免密）"
                        />
                      </div>
                    </div>

                    <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                      <div className="space-y-1">
                        <label htmlFor="kw-share-name" className="kw-text-meta font-medium text-[var(--color-text-secondary)]">
                          备注名称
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
                        <label htmlFor="kw-share-max" className="kw-text-meta font-medium text-[var(--color-text-secondary)]">
                          最多访问次数
                        </label>
                        <input
                          id="kw-share-max"
                          type="number"
                          min={0}
                          inputMode="numeric"
                          className="kw-input font-mono tabular"
                          value={maxUses}
                          onChange={(e) => setMaxUses(e.target.value)}
                          placeholder="0 不限，1 阅后即焚"
                        />
                      </div>
                    </div>

                    {targetType === 'service' && !hasDetectedPage && (
                      <div className="space-y-1">
                        <label htmlFor="kw-share-subpath" className="kw-text-meta font-medium text-[var(--color-text-secondary)]">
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

                    {targetType !== 'static' && (
                      <div className="space-y-1.5">
                        <div className="kw-text-meta font-medium text-[var(--color-text-secondary)]">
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
                        <div className="px-0.5 text-xs text-[var(--color-text-secondary)]">
                          {CAP_OPTIONS.find((c) => c.value === capability)?.desc}
                        </div>
                      </div>
                    )}
                  </div>
                </motion.div>
              )}
            </AnimatePresence>
          </div>

          {/* Direct Jump to First-Class Shares Center (Contextual Mode) */}
          {isContextualService && (
            <button
              type="button"
              onClick={handleOpenCenter}
              className="flex h-10 w-full cursor-pointer items-center justify-between gap-2 rounded-[var(--radius-md)] border border-[var(--color-border-subtle)] bg-[var(--color-bg-surface)] px-3.5 text-left kw-text-meta font-medium text-[var(--color-text-secondary)] transition-colors hover:bg-[var(--color-bg-canvas)] hover:text-[var(--color-text-primary)]"
            >
              <span className="flex min-w-0 items-center gap-2">
                <History className="h-3.5 w-3.5 shrink-0 text-[var(--color-text-muted)]" />
                <span className="truncate">前往分享中心管理全部链接</span>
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
          )}
        </div>
      )}
    </GlassSheet>
  );
}

import { useEffect, useMemo, useRef, useState } from 'react';
import {
  Check,
  ChevronDown,
  Folder,
  Globe,
  Link2,
  Loader2,
  Lock,
  Pencil,
  Radar,
  Shield,
  Sparkles,
  Trash2,
  Wifi
} from 'lucide-react';
import { AnimatePresence, motion } from 'motion/react';
import { toast } from 'sonner';
import { GlassSheet } from '../components/GlassSheet';
import { GlassIconTile, ServiceAvatar } from '../components/ServiceAvatar';
import { Switch } from '../components/Switch';
import {
  api,
  formatServiceTarget,
  parseServiceTarget,
  publicOrigin,
  serviceAccessMode,
  slugPreview
} from '../lib/api';
import {
  ACCESS_MODES,
  ICON_CATEGORIES,
  VECTOR_PRESETS,
  accessModeMeta,
  type IconCategoryKey
} from '../lib/icons';
import { useKeyway } from '../lib/store';
import type { AccessMode, ListeningPort } from '../lib/types';

const PERM_ICON: Record<AccessMode, typeof Lock> = {
  private: Lock,
  lan: Wifi,
  lan_only: Shield,
  public: Globe
};

export function ServiceEditorSheet() {
  const {
    editorState,
    closeEditor,
    services,
    settings,
    reloadServices,
    clearFaviconFail,
    confirm
  } = useKeyway();

  const editing = Boolean(editorState.service);
  const src = editorState.service || editorState.preset || {};

  // Core fields (supports both HTTP/HTTPS Reverse Proxy and native scheme=static Local Hosting)
  const [name, setName] = useState('');
  const [targetKind, setTargetKind] = useState<'proxy' | 'static'>('proxy');
  const [targetInput, setTargetInput] = useState('');
  const [staticPath, setStaticPath] = useState('');
  const [accessMode, setAccessMode] = useState<AccessMode>('private');
  const [iconVal, setIconVal] = useState('');

  // Optional progressive-disclosure fields
  const [iconPickerOpen, setIconPickerOpen] = useState(false);
  const [iconCat, setIconCat] = useState<IconCategoryKey>('all');
  const [moreOpen, setMoreOpen] = useState(false);
  const [category, setCategory] = useState('');
  const [description, setDescription] = useState('');
  const [pathSlug, setPathSlug] = useState('');
  const [backendPath, setBackendPath] = useState('');
  const [healthPath, setHealthPath] = useState('');
  const [rootPaths, setRootPaths] = useState('');
  const [bwMB, setBwMB] = useState('');
  const [websocket, setWebsocket] = useState(true);
  const [preserveHost, setPreserveHost] = useState(false);
  const [insecureSkipVerify, setInsecureSkipVerify] = useState(false);

  // Smart live port discovery & background connectivity check
  const [ports, setPorts] = useState<ListeningPort[]>([]);
  const [portsLoading, setPortsLoading] = useState(false);
  const [probeState, setProbeState] = useState<
    | { status: 'idle' }
    | { status: 'checking' }
    | { status: 'ok'; ms: number; httpStatus: number }
    | { status: 'fail'; error: string }
  >({ status: 'idle' });
  const [errMsg, setErrMsg] = useState('');
  const [saving, setSaving] = useState(false);
  const probeSeqRef = useRef(0);

  const parsed = useMemo(() => parseServiceTarget(targetInput), [targetInput]);
  const effectiveBackendPath = backendPath.trim() || parsed.backendPath;
  const isStaticMode = targetKind === 'static';
  const staticPathValid = staticPath.trim().startsWith('/') && staticPath.trim().length > 1;
  const targetValid = isStaticMode ? staticPathValid : parsed.valid;

  // Reset form when opening
  useEffect(() => {
    if (!editorState.open) return;
    const initialStatic = src.scheme === 'static';
    setTargetKind(initialStatic ? 'static' : 'proxy');
    setName(src.name || '');
    setTargetInput(
      !initialStatic && src.port
        ? formatServiceTarget(src.scheme, src.host || '127.0.0.1', src.port, src.backend_path)
        : ''
    );
    setStaticPath(initialStatic ? src.backend_path || '' : '');
    setAccessMode(serviceAccessMode(src));
    const rawIcon = (src.icon || '').trim();
    setIconVal(rawIcon === 'preset:video' ? 'preset:media' : rawIcon);
    setCategory(src.category || '');
    setDescription(src.description || '');
    setPathSlug((src.path || '').replace(/^\/+|\/+$/g, ''));
    setBackendPath(initialStatic ? '' : src.backend_path || '');
    setHealthPath(src.health_path || '');
    setRootPaths((src.root_paths || []).join(', '));
    setBwMB(src.bw_limit && src.bw_limit > 0 ? String(Number((src.bw_limit / 1048576).toFixed(2))) : '');
    setWebsocket(src.websocket !== false);
    setPreserveHost(Boolean(src.preserve_host));
    setInsecureSkipVerify(Boolean(src.insecure_skip_verify));
    setIconPickerOpen(false);
    setMoreOpen(false);
    setErrMsg('');
    setProbeState({ status: 'idle' });

    // Auto-discover running local ports silently when creating a new service
    if (!editorState.service) {
      setPortsLoading(true);
      api<{ ports?: ListeningPort[] }>('/_/api/system/ports')
        .then((res) => setPorts(res.ports || []))
        .catch(() => setPorts([]))
        .finally(() => setPortsLoading(false));
    } else {
      setPorts([]);
    }
  }, [editorState.open, editorState.service, editorState.preset]);

  // Silent auto connectivity check as soon as user enters a valid target
  const runProbe = async (
    scheme: 'http' | 'https',
    host: string,
    port: number,
    bp: string,
    hp: string,
    insecure: boolean
  ) => {
    const seq = ++probeSeqRef.current;
    setProbeState({ status: 'checking' });
    try {
      const res = await api<{
        reachable: boolean;
        tcp_ms: number;
        http_status: number;
        http_ms: number;
        error?: string;
      }>('/_/api/services/test', {
        method: 'POST',
        body: {
          scheme,
          host,
          port,
          backend_path: bp,
          health_path: hp,
          insecure_skip_verify: insecure
        }
      });
      if (seq !== probeSeqRef.current) return;
      if (res.reachable) {
        setProbeState({ status: 'ok', ms: res.tcp_ms, httpStatus: res.http_status });
      } else {
        setProbeState({ status: 'fail', error: res.error || '端口未响应' });
      }
    } catch {
      if (seq !== probeSeqRef.current) return;
      setProbeState({ status: 'idle' });
    }
  };

  useEffect(() => {
    if (!editorState.open) return;
    if (isStaticMode || !parsed.valid) {
      probeSeqRef.current++;
      setProbeState({ status: 'idle' });
      return;
    }
    const timer = window.setTimeout(() => {
      void runProbe(
        parsed.scheme,
        parsed.host,
        parsed.port,
        effectiveBackendPath,
        healthPath.trim(),
        insecureSkipVerify
      );
    }, 480);
    return () => clearTimeout(timer);
  }, [
    editorState.open,
    isStaticMode,
    parsed.valid,
    parsed.scheme,
    parsed.host,
    parsed.port,
    effectiveBackendPath,
    healthPath,
    insecureSkipVerify
  ]);

  const categories = useMemo(
    () => Array.from(new Set(services.map((s) => s.category).filter(Boolean) as string[])),
    [services]
  );

  const discoveredPorts = useMemo(() => {
    const unregistered = ports.filter((p) => !p.registered);
    return unregistered.slice(0, 8);
  }, [ports]);

  const advancedCount = useMemo(() => {
    let n = 0;
    if (category.trim()) n++;
    if (description.trim()) n++;
    if (pathSlug.trim()) n++;
    if (backendPath.trim()) n++;
    if (healthPath.trim()) n++;
    if (rootPaths.trim()) n++;
    if (Number(bwMB) > 0) n++;
    if (!websocket) n++;
    if (preserveHost) n++;
    if (insecureSkipVerify) n++;
    return n;
  }, [category, description, pathSlug, backendPath, healthPath, rootPaths, bwMB, websocket, preserveHost, insecureSkipVerify]);

  const selectedModeMeta = accessModeMeta(accessMode);

  const previewSvc = useMemo(
    () => ({ name: name || 'A', path: pathSlug, category, icon: iconVal }),
    [name, pathSlug, category, iconVal]
  );

  const cleanPortLabel = (p: ListeningPort) =>
    (p.suggested_name || p.process || '')
      .replace(/\uFFFD/g, '')
      .replace(/\s*\(\d+\)\s*$/, '')
      .trim();

  const handlePickPort = (p: ListeningPort) => {
    const h = p.host && p.host !== '0.0.0.0' && p.host !== '::' ? p.host : '127.0.0.1';
    setTargetInput(h === '127.0.0.1' ? String(p.port) : `${h}:${p.port}`);
    if (!name.trim()) {
      setName(cleanPortLabel(p) || `服务 ${p.port}`);
    }
    setErrMsg('');
  };

  const handleSubmit = async (e?: React.FormEvent) => {
    e?.preventDefault();
    setErrMsg('');
    if (!targetValid) {
      setErrMsg(
        isStaticMode
          ? '请输入有效的服务器绝对路径，例如 /var/www/site 或 /home/user/report.html'
          : '请输入有效端口或地址，例如 8080 或 100.64.0.12:3000'
      );
      return;
    }
    const finalName = name.trim() || (isStaticMode ? '静态站点' : `服务 ${parsed.port}`);

    const payload: Record<string, unknown> = {
      name: finalName,
      description: description.trim(),
      category: category.trim(),
      scheme: isStaticMode ? 'static' : parsed.scheme,
      host: isStaticMode ? '' : parsed.host,
      port: isStaticMode ? 0 : parsed.port,
      backend_path: isStaticMode ? staticPath.trim() : effectiveBackendPath,
      health_path: isStaticMode ? '' : healthPath.trim(),
      websocket: isStaticMode ? false : websocket,
      preserve_host: isStaticMode ? false : preserveHost,
      insecure_skip_verify: isStaticMode ? false : insecureSkipVerify,
      access_mode: accessMode,
      no_auth: accessMode === 'public',
      root_paths: rootPaths
        .split(/[\s,]+/)
        .map((s) => s.trim())
        .filter(Boolean),
      bw_limit: Math.max(0, Math.round((Number(bwMB) || 0) * 1048576)),
      icon: iconVal
    };
    const cleanSlug = pathSlug.trim().replace(/^\/+|\/+$/g, '');
    if (cleanSlug) payload.path = '/' + cleanSlug;
    else if (editing && editorState.service) payload.path = editorState.service.path;

    setSaving(true);
    try {
      if (editing && editorState.service) {
        await api(`/_/api/services/${encodeURIComponent(editorState.service.id)}`, {
          method: 'PUT',
          body: payload
        });
        clearFaviconFail(editorState.service.id);
        toast.success(`已保存 ${finalName}`);
      } else {
        await api('/_/api/services', { method: 'POST', body: payload });
        toast.success(`已上线 ${finalName}`);
      }
      closeEditor();
      await reloadServices();
    } catch (err: any) {
      setErrMsg(err.message || '保存失败');
    } finally {
      setSaving(false);
    }
  };

  const handleDelete = async () => {
    const svc = editorState.service;
    if (!svc) return;
    const ok = await confirm({
      title: `删除「${svc.name}」`,
      message: `将移除路径 /p${svc.path}/ 的转发规则及绑定访问令牌，后端进程本身不受影响。`,
      confirmLabel: '删除服务',
      danger: true
    });
    if (!ok) return;
    try {
      await api(`/_/api/services/${encodeURIComponent(svc.id)}`, { method: 'DELETE' });
      toast.success(`已删除 ${svc.name}`);
      closeEditor();
      await reloadServices();
    } catch (err: any) {
      toast.error(err.message || '删除失败');
    }
  };

  return (
    <GlassSheet
      open={editorState.open}
      onOpenChange={(v) => {
        if (!v) closeEditor();
      }}
      title={editing ? `编辑「${editorState.service?.name}」` : '添加应用'}
      maxWidthClass="max-w-[var(--kw-modal-w-md)]"
      footer={
        <div className="space-y-2">
          {!targetValid && !editing && (
            <p className="text-center text-xs text-[var(--color-text-secondary)]">
              {isStaticMode
                ? '请填写服务器本地目录或文件绝对路径后即可上线'
                : '请填写有效端口或内网服务地址后即可上线'}
            </p>
          )}
          <div className="flex items-center gap-2">
            {editing && (
              <button
                type="button"
                onClick={() => void handleDelete()}
                className="flex h-10 w-10 shrink-0 items-center justify-center rounded-[var(--radius-sm)] border border-red-500/25 bg-red-500/8 text-[var(--t-danger)] transition-colors hover:bg-red-500/15"
                aria-label="删除服务"
              >
                <Trash2 className="h-4 w-4" />
              </button>
            )}
            <button
              type="button"
              disabled={saving || !targetValid}
              onClick={() => void handleSubmit()}
              className="kw-btn-primary h-11 flex-1 rounded-full text-sm"
            >
              {saving ? (
                <>
                  <Loader2 className="h-4 w-4 animate-spin" />
                  <span>处理中…</span>
                </>
              ) : editing ? (
                '保存修改'
              ) : (
                '添加并上线'
              )}
            </button>
          </div>
        </div>
      }
    >
      <form onSubmit={(e) => void handleSubmit(e)} className="space-y-4">
        {errMsg && (
          <div
            role="alert"
            className="rounded-[var(--radius-lg)] border border-red-500/25 bg-red-500/10 px-3.5 py-2.5 kw-text-meta text-red-600 dark:text-red-400"
          >
            {errMsg}
          </div>
        )}

        {/* 1. Zero-Typing Local Port Discovery Strip (Create + Proxy Mode) */}
        {!editing && !isStaticMode && (portsLoading || discoveredPorts.length > 0) && (
          <div className="space-y-2">
            <div className="flex items-center gap-1.5 text-xs font-semibold text-[var(--kw-text-2)]">
              <Radar className={`h-3.5 w-3.5 text-blue-500 ${portsLoading ? 'animate-spin' : ''}`} />
              <span>{portsLoading ? '正在发现本机运行中的服务…' : '点选运行中的本机端口一键填入'}</span>
            </div>
            {discoveredPorts.length > 0 && (
              <div
                className={`no-scrollbar flex flex-nowrap items-center gap-2 overflow-x-auto py-0.5 ${
                  discoveredPorts.length > 3 ? 'kw-scroll-mask-x pr-6' : ''
                }`}
              >
                {discoveredPorts.map((p) => {
                  const active = parsed.valid && parsed.port === p.port;
                  return (
                    <button
                      key={`${p.host}:${p.port}`}
                      type="button"
                      onClick={() => handlePickPort(p)}
                      className={`inline-flex h-8 shrink-0 items-center gap-1.5 rounded-full border px-3 text-xs font-medium transition-colors ${
                        active
                          ? 'border-[var(--color-accent-primary)] bg-[var(--color-accent-primary-soft)] text-[var(--color-accent-primary)] shadow-[var(--shadow-sm)]'
                          : 'kw-btn-sec border-[var(--color-border-subtle)] text-[var(--color-text-primary)]'
                      }`}
                    >
                      <span className="h-1.5 w-1.5 shrink-0 rounded-full bg-emerald-600" />
                      <span className="font-mono font-semibold">:{p.port}</span>
                      {cleanPortLabel(p) && (
                        <span className="text-[var(--color-text-secondary)]">
                          {cleanPortLabel(p)}
                        </span>
                      )}
                    </button>
                  );
                })}
              </div>
            )}
          </div>
        )}

        {/* 2. Live App Icon + Name Row */}
        <div className="flex items-center gap-3.5 rounded-[var(--radius-sm)] border border-[var(--t-border-subtle)] bg-[var(--t-bg-surface)] p-3">
          <button
            type="button"
            onClick={() => setIconPickerOpen((v) => !v)}
            title="点击更换应用图标"
            aria-label="更换应用图标"
            className="group relative shrink-0 cursor-pointer"
          >
            <ServiceAvatar svc={previewSvc} size="lg" />
            <span className="absolute -right-1 -bottom-1 flex h-5 w-5 items-center justify-center rounded-full border border-white bg-[var(--color-accent-primary)] text-white">
              <Pencil className="h-2.5 w-2.5" />
            </span>
          </button>

          <div className="min-w-0 flex-1 space-y-1.5">
            <input
              type="text"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="输入应用名称（如 Open WebUI）"
              aria-label="应用名称"
              className="w-full rounded-[var(--radius-sm)] border border-[var(--color-border-subtle)] bg-[var(--color-bg-canvas)] px-2.5 py-1.5 text-base font-semibold tracking-tight text-[var(--t-text-primary)] placeholder:font-normal placeholder:text-[var(--t-text-muted)] focus:border-[var(--color-accent-primary)] focus:bg-[var(--color-bg-surface)] focus:outline-none md:text-sm"
            />
            <div className="truncate px-0.5 font-mono text-xs text-[var(--t-text-muted)]">
              {publicOrigin(settings).replace(/^https?:\/\//, '')}/p/{slugPreview(pathSlug, name)}/
            </div>
          </div>
        </div>

        {/* Categorized 48-Icon Apple Liquid Glass Picker */}
        <AnimatePresence initial={false}>
          {iconPickerOpen && (
            <motion.div
              initial={{ opacity: 0, height: 0 }}
              animate={{ opacity: 1, height: 'auto' }}
              exit={{ opacity: 0, height: 0 }}
              transition={{ duration: 0.16, ease: [0.2, 0, 0, 1] }}
              className="overflow-hidden"
            >
              <div className="space-y-3 rounded-[var(--radius-md)] border border-[var(--color-border-subtle)] bg-[var(--color-bg-canvas)] p-3.5">
                <div className="flex items-center justify-between gap-2">
                  <div className="flex items-center gap-1.5">
                    <Chip active={iconVal === ''} onClick={() => setIconVal('')}>
                      <Sparkles className="mr-1 inline h-3 w-3" />
                      自动匹配
                    </Chip>
                    <Chip active={iconVal === 'none'} onClick={() => setIconVal('none')}>
                      首字母
                    </Chip>
                  </div>
                  <button
                    type="button"
                    onClick={() => setIconPickerOpen(false)}
                    className="kw-btn-ghost h-7 rounded-full px-2.5 text-xs text-[var(--color-text-primary)]"
                  >
                    完成
                  </button>
                </div>

                {/* Single-row scrollable category pills */}
                <div className="kw-scroll-mask-x no-scrollbar flex flex-nowrap items-center gap-1.5 overflow-x-auto pr-5">
                  {ICON_CATEGORIES.map((cat) => {
                    const active = iconCat === cat.key;
                    return (
                      <button
                        key={cat.key}
                        type="button"
                        onClick={() => setIconCat(cat.key)}
                        className={`h-7 shrink-0 cursor-pointer rounded-full border px-2.5 text-xs font-medium transition-colors ${
                          active
                            ? 'border-[var(--color-accent-primary)] bg-[var(--color-bg-surface)] font-semibold text-[var(--color-accent-primary)] shadow-[var(--shadow-sm)]'
                            : 'border-transparent bg-transparent text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-surface)]'
                        }`}
                      >
                        {cat.label}
                      </button>
                    );
                  })}
                </div>

                <div className="kw-scroll-clean grid max-h-52 grid-cols-6 gap-2 overflow-y-auto pr-0.5">
                  {VECTOR_PRESETS.filter((p) => iconCat === 'all' || p.category === iconCat).map(
                    ({ key, label, examples, Icon, tone }) => {
                      const val = `preset:${key}`;
                      const active = iconVal === val;
                      return (
                        <button
                          key={key}
                          type="button"
                          title={`${label}（${examples}）`}
                          aria-label={label}
                          onClick={() => {
                            setIconVal(val);
                            setIconPickerOpen(false);
                          }}
                          className={`flex h-12 cursor-pointer flex-col items-center justify-center rounded-[var(--radius-sm)] border transition-colors ${
                            active
                              ? 'border-[var(--color-accent-primary)] bg-[var(--color-accent-primary-soft)] ring-2 ring-[var(--color-accent-primary)]/25'
                              : 'border-transparent bg-[var(--color-bg-surface)] hover:border-[var(--color-border-control)]'
                          }`}
                        >
                          <GlassIconTile presetKey={key} icon={Icon} tone={tone} variant="jewel" size="sm" className="h-9 w-9" />
                        </button>
                      );
                    }
                  )}
                </div>
              </div>
            </motion.div>
          )}
        </AnimatePresence>

        {/* 3. Target Mode + Smart Address / Local Static Input */}
        <div className="space-y-2">
          <div className="kw-segmented grid w-full grid-cols-2">
            <button
              type="button"
              data-active={!isStaticMode ? 'true' : 'false'}
              onClick={() => {
                setTargetKind('proxy');
                setErrMsg('');
              }}
              className="kw-seg-btn w-full text-xs"
            >
              <Link2 className="h-3.5 w-3.5" />
              <span>反向代理 (HTTP/HTTPS)</span>
            </button>
            <button
              type="button"
              data-active={isStaticMode ? 'true' : 'false'}
              onClick={() => {
                setTargetKind('static');
                setErrMsg('');
              }}
              className="kw-seg-btn w-full text-xs"
            >
              <Folder className="h-3.5 w-3.5" />
              <span>本地静态托管 (目录/文件)</span>
            </button>
          </div>

          {isStaticMode ? (
            <div className="space-y-1.5">
              <div className="flex items-center justify-between gap-2 px-0.5">
                <label htmlFor="kw-svc-static" className="kw-text-meta font-semibold text-[var(--kw-text)]">
                  本地路径 <span className="text-[var(--color-accent-danger)]">*</span>
                </label>
                <span className="text-xs text-[var(--kw-text-3)]">零额外进程，Go 原生只读托管</span>
              </div>
              <input
                id="kw-svc-static"
                type="text"
                autoCapitalize="none"
                autoCorrect="off"
                spellCheck={false}
                value={staticPath}
                onChange={(e) => setStaticPath(e.target.value)}
                placeholder="/var/www/docs 或 /home/user/reports/index.html"
                className="kw-input font-mono"
              />
            </div>
          ) : (
            <div className="space-y-1.5">
              <div className="flex items-center justify-between gap-2 px-0.5">
                <label htmlFor="kw-svc-target" className="kw-text-meta font-semibold text-[var(--kw-text)]">
                  服务地址 <span className="text-[var(--color-accent-danger)]">*</span>
                </label>
                <span className="text-xs tabular">
                  {probeState.status === 'checking' && (
                    <span className="inline-flex items-center gap-1 text-[var(--kw-text-3)]">
                      <Loader2 className="h-3 w-3 animate-spin" />
                      正在探测…
                    </span>
                  )}
                  {probeState.status === 'ok' && (
                    <span className="inline-flex items-center gap-1 font-medium text-emerald-600 dark:text-emerald-400">
                      <Check className="h-3.5 w-3.5" />
                      可达 · {probeState.ms < 1 ? '<1ms' : `${probeState.ms}ms`}
                      {probeState.httpStatus > 0 ? ` (HTTP ${probeState.httpStatus})` : ''}
                    </span>
                  )}
                  {probeState.status === 'fail' && (
                    <button
                      type="button"
                      onClick={() =>
                        parsed.valid &&
                        void runProbe(
                          parsed.scheme,
                          parsed.host,
                          parsed.port,
                          effectiveBackendPath,
                          healthPath.trim(),
                          insecureSkipVerify
                        )
                      }
                      className="font-medium text-amber-600 hover:underline dark:text-amber-400"
                    >
                      暂未响应（仍可先保存）· 重测
                    </button>
                  )}
                  {probeState.status === 'idle' && (
                    <span className="text-[var(--kw-text-3)]">输入端口或粘贴内网 URL</span>
                  )}
                </span>
              </div>

              <input
                id="kw-svc-target"
                type="text"
                inputMode="url"
                autoCapitalize="none"
                autoCorrect="off"
                spellCheck={false}
                value={targetInput}
                onChange={(e) => setTargetInput(e.target.value)}
                placeholder="端口 8080，或 IP:端口 / URL"
                className="kw-input font-mono"
              />

              {parsed.valid && (
                <div className="flex items-center justify-between px-1 font-mono text-xs text-[var(--t-text-muted)]">
                  <span className="truncate">
                    目标：{parsed.scheme}://{parsed.host}:{parsed.port}
                    {effectiveBackendPath}
                  </span>
                </div>
              )}
            </div>
          )}
        </div>

        {/* 4. Compact 1-Row 4-Mode Access Segmented Selector */}
        <div className="space-y-2">
          <div className="px-0.5 kw-text-meta font-medium text-[var(--t-text-primary)]">谁可以访问</div>
          <div className="grid grid-cols-4 gap-1 rounded-[var(--radius-md)] border border-[var(--t-border-subtle)] bg-[var(--t-bg-subtle)] p-1">
            {ACCESS_MODES.map((m) => {
              const active = accessMode === m.key;
              const Icon = PERM_ICON[m.key];
              return (
                <button
                  key={m.key}
                  type="button"
                  onClick={() => setAccessMode(m.key)}
                  className={`relative z-10 isolate flex h-11 flex-col items-center justify-center gap-0.5 rounded-[var(--radius-sm)] text-xs font-semibold transition-colors ${
                    active ? m.activeSegmentClass : 'text-[var(--t-text-secondary)] hover:text-[var(--t-text-primary)]'
                  }`}
                >
                  {active && (
                    <motion.span
                      layoutId="editor-access-pill"
                      transition={{ duration: 0.14, ease: [0.16, 1, 0.3, 1] }}
                      className="kw-nav-item-active absolute inset-0 -z-10 rounded-[var(--radius-sm)]"
                    />
                  )}
                  <Icon className="h-3.5 w-3.5" strokeWidth={active ? 2.2 : 1.75} />
                  <span className="leading-none">{m.shortLabel}</span>
                </button>
              );
            })}
          </div>
          <p className="flex flex-wrap items-center gap-1.5 px-1 text-xs leading-relaxed text-[var(--t-text-secondary)]">
            <span
              className={`inline-flex h-6 shrink-0 items-center rounded-full px-2 text-xs font-semibold leading-none ${selectedModeMeta.toneClass}`}
            >
              {selectedModeMeta.label}
            </span>
            <span>{selectedModeMeta.desc}</span>
          </p>
        </div>

        {/* 5. Progressive Disclosure: More & Advanced Options (Collapsed by default!) */}
        <div className="overflow-hidden rounded-[var(--radius-md)] border border-[var(--t-border-subtle)] bg-[var(--t-bg-surface)]">
          <button
            type="button"
            onClick={() => setMoreOpen((v) => !v)}
            className="flex h-11 w-full items-center justify-between px-4 text-left kw-text-meta font-medium text-[var(--t-text-primary)]"
          >
            <span className="flex items-center gap-2">
              <span>自定义路径、分类与高级路由</span>
              {advancedCount > 0 && (
                <span className="rounded-[var(--radius-xs)] bg-[var(--t-accent-soft)] px-1.5 py-0.5 text-xs font-medium text-[var(--t-accent)] tabular">
                  {advancedCount} 项
                </span>
              )}
            </span>
            <ChevronDown
              className={`h-4 w-4 text-[var(--t-text-muted)] transition-transform duration-150 ${moreOpen ? 'rotate-180' : ''}`}
            />
          </button>

          <AnimatePresence initial={false}>
            {moreOpen && (
              <motion.div
                initial={{ opacity: 0, height: 0 }}
                animate={{ opacity: 1, height: 'auto' }}
                exit={{ opacity: 0, height: 0 }}
                transition={{ duration: 0.2, ease: [0.16, 1, 0.3, 1] }}
                className="overflow-hidden border-t border-[var(--kw-hairline)]"
              >
                <div className="space-y-4 p-4">
                  {/* Category with 1-tap existing chips */}
                  <div className="space-y-1.5">
                    <label htmlFor="kw-svc-cat" className="block kw-text-meta font-medium text-[var(--kw-text-2)]">分组分类</label>
                    <input
                      id="kw-svc-cat"
                      type="text"
                      className="kw-input"
                      value={category}
                      onChange={(e) => setCategory(e.target.value)}
                      placeholder="例如 AI / 开发工具 / 运维监控"
                    />
                    {categories.length > 0 && (
                      <div className="flex flex-wrap gap-1.5 pt-1">
                        {categories.map((c) => (
                          <Chip key={c} active={category === c} onClick={() => setCategory(category === c ? '' : c)}>
                            {c}
                          </Chip>
                        ))}
                      </div>
                    )}
                  </div>

                  <div className="space-y-1.5">
                    <label htmlFor="kw-svc-desc" className="block kw-text-meta font-medium text-[var(--kw-text-2)]">一句话简介</label>
                    <input
                      id="kw-svc-desc"
                      type="text"
                      className="kw-input"
                      value={description}
                      onChange={(e) => setDescription(e.target.value)}
                      placeholder="显示在应用卡片名称下方（可选）"
                    />
                  </div>

                  <div className="space-y-1.5">
                    <label htmlFor="kw-svc-slug" className="block kw-text-meta font-medium text-[var(--kw-text-2)]">自定义网关路径</label>
                    <div className="flex h-11 items-center overflow-hidden rounded-[var(--radius-md)] border border-[var(--kw-hairline)] bg-[var(--kw-input-bg)] focus-within:border-[var(--kw-accent)] focus-within:ring-2 focus-within:ring-[var(--kw-accent-soft)]">
                      <span className="flex h-full items-center border-r border-[var(--kw-hairline)] bg-[var(--kw-well)] px-3 font-mono kw-text-meta text-[var(--kw-text-2)]">
                        /p/
                      </span>
                      <input
                        id="kw-svc-slug"
                        type="text"
                        value={pathSlug}
                        onChange={(e) => setPathSlug(e.target.value)}
                        placeholder="留空按名称自动生成"
                        className="kw-cmd-input h-full min-w-0 flex-1 bg-transparent px-3 font-mono text-sm text-[var(--kw-text)] focus:outline-none"
                      />
                      <span className="flex h-full items-center border-l border-[var(--kw-hairline)] bg-[var(--kw-well)] px-3 font-mono kw-text-meta text-[var(--kw-text-2)]">
                        /
                      </span>
                    </div>
                  </div>

                  {!isStaticMode && (
                    <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                      <div className="space-y-1.5">
                        <label htmlFor="kw-svc-bpath" className="block kw-text-meta font-medium text-[var(--kw-text-2)]">后端子路径</label>
                        <input
                          id="kw-svc-bpath"
                          type="text"
                          className="kw-input font-mono"
                          value={backendPath}
                          onChange={(e) => setBackendPath(e.target.value)}
                          placeholder="/app 或 /index.html"
                        />
                      </div>
                      <div className="space-y-1.5">
                        <label htmlFor="kw-svc-hpath" className="block kw-text-meta font-medium text-[var(--kw-text-2)]">HTTP 探活路径</label>
                        <input
                          id="kw-svc-hpath"
                          type="text"
                          className="kw-input font-mono"
                          value={healthPath}
                          onChange={(e) => setHealthPath(e.target.value)}
                          placeholder="留空执行 TCP 探活"
                        />
                      </div>
                    </div>
                  )}

                  <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                    <div className="space-y-1.5">
                      <label htmlFor="kw-svc-rpaths" className="block kw-text-meta font-medium text-[var(--kw-text-2)]">根路径直通</label>
                      <input
                        id="kw-svc-rpaths"
                        type="text"
                        className="kw-input font-mono"
                        value={rootPaths}
                        onChange={(e) => setRootPaths(e.target.value)}
                        placeholder="/webhook, /health"
                      />
                    </div>
                    <div className="space-y-1.5">
                      <label htmlFor="kw-svc-bw" className="block kw-text-meta font-medium text-[var(--kw-text-2)]">限速 (MB/s)</label>
                      <input
                        id="kw-svc-bw"
                        type="number"
                        min={0}
                        step="0.1"
                        className="kw-input font-mono"
                        value={bwMB}
                        onChange={(e) => setBwMB(e.target.value)}
                        placeholder="0 不限"
                      />
                    </div>
                  </div>

                  {!isStaticMode && (
                    <div className="space-y-2 pt-1">
                      <SwitchRow
                        title="允许 WebSocket"
                        desc="终端、Jupyter、AI 对话流默认开启"
                        checked={websocket}
                        onChange={setWebsocket}
                      />
                      <SwitchRow
                        title="保留原始 Host 头"
                        desc="仅后端校验 Host 时开启"
                        checked={preserveHost}
                        onChange={setPreserveHost}
                      />
                      <SwitchRow
                        title="跳过后端 HTTPS 证书校验"
                        desc="适用于自签证书内网服务"
                        checked={insecureSkipVerify}
                        onChange={setInsecureSkipVerify}
                      />
                    </div>
                  )}
                </div>
              </motion.div>
            )}
          </AnimatePresence>
        </div>
      </form>
    </GlassSheet>
  );
}

function Chip({
  active,
  onClick,
  children
}: {
  active: boolean;
  onClick: () => void;
  children: React.ReactNode;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      className={`inline-flex h-7 shrink-0 cursor-pointer items-center gap-1 whitespace-nowrap rounded-[var(--radius-sm)] border px-3 text-xs font-medium transition-colors ${
        active
          ? 'border-[var(--color-accent-primary)] bg-[var(--color-accent-primary)] text-[var(--color-text-on-accent)]'
          : 'border-[var(--t-border-control)] bg-[var(--color-bg-surface)] text-[var(--t-text-secondary)] hover:border-[var(--t-border-strong)] hover:text-[var(--t-text-primary)]'
      }`}
    >
      {children}
    </button>
  );
}

function SwitchRow({
  title,
  desc,
  checked,
  onChange
}: {
  title: string;
  desc: string;
  checked: boolean;
  onChange: (v: boolean) => void;
}) {
  return (
    <div className="flex items-center justify-between gap-4 rounded-[var(--radius-md)] border border-[var(--t-border-subtle)] bg-[var(--t-bg-subtle)] px-3.5 py-2.5">
      <div className="min-w-0 flex-1">
        <div className="kw-text-meta font-medium text-[var(--t-text-primary)]">{title}</div>
        <div className="mt-0.5 text-xs text-[var(--t-text-secondary)]">{desc}</div>
      </div>
      <Switch checked={checked} onChange={() => onChange(!checked)} ariaLabel={title} />
    </div>
  );
}

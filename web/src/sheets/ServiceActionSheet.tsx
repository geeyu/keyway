import { useRef } from 'react';
import {
  ArrowDown,
  ArrowUp,
  Copy,
  ExternalLink,
  Globe,
  Info,
  Lock,
  Pencil,
  Share2,
  Shield,
  Smartphone,
  Trash2,
  Wifi
} from 'lucide-react';
import { toast } from 'sonner';
import { GlassSheet } from '../components/GlassSheet';
import { ServiceAvatar } from '../components/ServiceAvatar';
import {
  api,
  copyText,
  lanOrigin,
  publicOrigin,
  serviceAccessMode,
  serviceAppURL,
  serviceProxyURL
} from '../lib/api';
import { accessModeMeta } from '../lib/icons';
import { useKeyway } from '../lib/store';
import type { AccessMode, Service } from '../lib/types';

const PERM_GLYPH: Record<AccessMode, typeof Lock> = {
  private: Lock,
  lan: Wifi,
  lan_only: Shield,
  public: Globe
};

export function ServiceActionSheet() {
  const {
    actionSvc,
    setActionSvc,
    services,
    health,
    settings,
    activeServiceId,
    workspacePages,
    openShare,
    setDetailSvc,
    openEditor,
    openApp,
    confirm,
    reloadServices
  } = useKeyway();

  const lastSvcRef = useRef<Service | null>(null);
  if (actionSvc) lastSvcRef.current = actionSvc;
  const svc = actionSvc || lastSvcRef.current;

  const close = () => setActionSvc(null);
  const mode = svc ? serviceAccessMode(svc) : 'private';
  const modeMeta = accessModeMeta(mode);
  const PermIcon = PERM_GLYPH[mode];
  const lan = lanOrigin(settings);
  const pub = publicOrigin(settings);
  const h = svc ? health[svc.id] : undefined;

  const sameCat = svc
    ? services
        .filter((s) => (s.category || '') === (svc.category || ''))
        .sort((a, b) => (a.sort_order || 0) - (b.sort_order || 0))
    : [];
  const idxInCat = svc ? sameCat.findIndex((s) => s.id === svc.id) : -1;
  const canMoveUp = idxInCat > 0;
  const canMoveDown = idxInCat >= 0 && idxInCat < sameCat.length - 1;

  const moveService = async (delta: number) => {
    if (!svc) return;
    const cat = svc.category || '';
    const idx = sameCat.findIndex((s) => s.id === svc.id);
    const targetIdx = idx + delta;
    if (idx === -1 || targetIdx < 0 || targetIdx >= sameCat.length) return;

    const swapped = sameCat.slice();
    [swapped[idx], swapped[targetIdx]] = [swapped[targetIdx], swapped[idx]];

    const byCat = new Map<string, Service[]>();
    for (const s of services) {
      const c = s.category || '';
      if (!byCat.has(c)) byCat.set(c, []);
      byCat.get(c)!.push(s);
    }
    byCat.set(cat, swapped);

    const items: { id: string; sort_order: number; category: string }[] = [];
    let order = 0;
    for (const [c, list] of byCat.entries()) {
      for (const item of list) {
        items.push({ id: item.id, sort_order: order++, category: c });
      }
    }
    close();
    try {
      await api('/_/api/services/layout', { method: 'PUT', body: { items } });
      await reloadServices();
      toast.success('已更新排序');
    } catch (err: any) {
      toast.error(err.message || '保存排序失败');
    }
  };

  const handleDelete = async () => {
    if (!svc) return;
    const target = svc;
    close();
    const ok = await confirm({
      title: `删除「${target.name}」`,
      message: `将移除路径 /p${target.path}/ 的转发规则及绑定到该服务的访问令牌，后端进程本身不受影响。`,
      confirmLabel: '删除服务',
      danger: true
    });
    if (!ok) return;
    try {
      await api(`/_/api/services/${encodeURIComponent(target.id)}`, { method: 'DELETE' });
      toast.success(`已删除 ${target.name}`);
      await reloadServices();
    } catch (err: any) {
      toast.error(err.message || '删除失败');
    }
  };

  const runAfterClose = (fn: () => void) => {
    close();
    setTimeout(fn, 240);
  };

  const activeSubpage = svc && activeServiceId === svc.id ? workspacePages[svc.id] || null : null;

  const primaryCopyURL = svc
    ? (mode === 'lan_only' && lan ? lan : pub) + serviceProxyURL(svc)
    : '';

  const subtitle = svc
    ? `${h?.status === 'up' ? `在线 ${h.latency_ms !== undefined && h.latency_ms < 1 ? '<1ms' : `${h.latency_ms ?? 0}ms`} · ` : h?.status === 'down' ? '离线 · ' : ''}/p${svc.path}/ → ${svc.host}:${svc.port}`
    : '';

  return (
    <GlassSheet
      open={Boolean(actionSvc)}
      onOpenChange={(v) => {
        if (!v) close();
      }}
      lead={svc ? <ServiceAvatar svc={svc} size="sm" /> : undefined}
      title={
        svc ? (
          <span className="flex min-w-0 items-center gap-2">
            <span className="truncate">{svc.name}</span>
            <span
              className={`inline-flex h-6 shrink-0 items-center gap-1 rounded-full px-2 text-xs font-semibold leading-none ${modeMeta.toneClass}`}
            >
              <PermIcon className="h-3 w-3 shrink-0" strokeWidth={2.25} />
              <span>{modeMeta.shortLabel}</span>
            </span>
          </span>
        ) : (
          ''
        )
      }
      subtitle={subtitle}
      maxWidthClass="max-w-[var(--kw-modal-w-sm)]"
    >
      {svc && (
        <div className="space-y-3">
          {/* Top 4-Tile Quick Grid */}
          <div className="grid grid-cols-4 gap-2">
            <QuickTile
              accent
              icon={<Smartphone className="h-4.5 w-4.5" strokeWidth={1.75} />}
              label="工作台打开"
              onClick={() => {
                close();
                openApp(svc);
              }}
            />
            {mode !== 'lan_only' ? (
              <QuickTile
                icon={<Share2 className="h-4.5 w-4.5" strokeWidth={1.75} />}
                label={activeSubpage ? '分享此页' : '临时分享'}
                onClick={() => runAfterClose(() => openShare(svc, activeSubpage))}
              />
            ) : (
              <QuickTile
                icon={<Wifi className="h-4.5 w-4.5" strokeWidth={1.75} />}
                label="复制内网"
                onClick={() => {
                  close();
                  void copyText((lan || pub) + serviceProxyURL(svc), '已复制内网链接');
                }}
              />
            )}
            <QuickTile
              icon={<Copy className="h-4.5 w-4.5" strokeWidth={1.75} />}
              label="复制链接"
              onClick={() => {
                close();
                void copyText(primaryCopyURL, '已复制访问链接');
              }}
            />
            <QuickTile
              icon={<Pencil className="h-4.5 w-4.5" strokeWidth={1.75} />}
              label="编辑"
              onClick={() => runAfterClose(() => openEditor(svc))}
            />
          </div>

          {/* Secondary Action Group */}
          <div className="overflow-hidden rounded-[var(--radius-md)] border border-[var(--t-border-subtle)] bg-[var(--t-bg-surface)]">
            <ActionRow
              icon={<Smartphone className="h-4 w-4" />}
              label="全屏独立 PWA App 壳打开"
              onClick={() => {
                close();
                window.location.href = serviceAppURL(svc);
              }}
            />
            <ActionRow
              icon={<ExternalLink className="h-4 w-4" />}
              label="浏览器新标签页打开"
              onClick={() => {
                close();
                window.open(serviceProxyURL(svc), '_blank', 'noopener');
              }}
            />
            {lan && mode !== 'lan_only' && (
              <ActionRow
                icon={<Wifi className="h-4 w-4" />}
                label="复制内网直连地址"
                onClick={() => {
                  close();
                  void copyText(lan + serviceProxyURL(svc), '已复制内网直连地址');
                }}
              />
            )}
            <ActionRow
              icon={<Info className="h-4 w-4" />}
              label="查看路由与探活详情"
              onClick={() => runAfterClose(() => setDetailSvc(svc))}
            />
            {sameCat.length > 1 && (
              <div className="flex min-h-12 items-center justify-between gap-3 border-t border-[var(--kw-hairline)] px-4">
                <span className="text-sm font-medium text-[var(--kw-text)]">调整分组排序</span>
                <div className="flex items-center gap-1.5">
                  <button
                    type="button"
                    disabled={!canMoveUp}
                    onClick={() => void moveService(-1)}
                    className="inline-flex h-8 items-center gap-1 rounded-full bg-[var(--kw-well)] px-3 text-[var(--font-size-meta)] font-medium text-[var(--kw-text)] transition-transform active:scale-95 disabled:opacity-35"
                  >
                    <ArrowUp className="h-3.5 w-3.5" />
                    <span>上移</span>
                  </button>
                  <button
                    type="button"
                    disabled={!canMoveDown}
                    onClick={() => void moveService(1)}
                    className="inline-flex h-8 items-center gap-1 rounded-full bg-[var(--kw-well)] px-3 text-[var(--font-size-meta)] font-medium text-[var(--kw-text)] transition-transform active:scale-95 disabled:opacity-35"
                  >
                    <ArrowDown className="h-3.5 w-3.5" />
                    <span>下移</span>
                  </button>
                </div>
              </div>
            )}
          </div>

          <button
            type="button"
            onClick={() => void handleDelete()}
            className="flex h-10 w-full items-center justify-center gap-2 rounded-[var(--radius-sm)] border border-red-500/25 bg-red-500/8 text-sm font-medium text-[var(--t-danger)] transition-colors hover:bg-red-500/14 active:scale-98"
          >
            <Trash2 className="h-4 w-4" />
            <span>删除服务</span>
          </button>
        </div>
      )}
    </GlassSheet>
  );
}

function QuickTile({
  icon,
  label,
  accent,
  onClick
}: {
  icon: React.ReactNode;
  label: string;
  accent?: boolean;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      className={`flex flex-col items-center justify-center gap-1.5 rounded-[var(--radius-md)] border px-2 py-3 text-xs font-medium transition-colors active:scale-[0.97] ${
        accent
          ? 'border-transparent bg-[var(--t-ink-bg)] text-[var(--t-ink-fg)] hover:bg-[var(--t-ink-hover)]'
          : 'border-[var(--t-border-subtle)] bg-[var(--t-bg-surface)] text-[var(--t-text-primary)] hover:border-[var(--t-border-control)] hover:bg-[var(--t-bg-subtle)]'
      }`}
    >
      <span className={accent ? '' : 'text-[var(--t-text-secondary)]'}>{icon}</span>
      <span className="leading-none">{label}</span>
    </button>
  );
}

function ActionRow({
  icon,
  label,
  onClick
}: {
  icon: React.ReactNode;
  label: string;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      className="flex min-h-12 w-full items-center gap-3 border-b border-[var(--kw-hairline)] px-4 text-left text-sm font-medium text-[var(--kw-text)] transition-colors last:border-b-0 active:bg-black/6 dark:active:bg-white/8"
    >
      <span className="shrink-0 text-[var(--kw-text-2)]">{icon}</span>
      <span className="flex-1 truncate">{label}</span>
    </button>
  );
}

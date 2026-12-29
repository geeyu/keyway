import { useRef } from 'react';
import { Copy, ExternalLink, Globe, Lock, Pencil, Share2, Shield, Smartphone, Wifi } from 'lucide-react';
import type { AccessMode, Service } from '../lib/types';
import { GlassSheet } from '../components/GlassSheet';
import { ServiceAvatar } from '../components/ServiceAvatar';
import { Sparkline } from '../components/Sparkline';
import {
  copyText,
  fmtRate,
  lanOrigin,
  publicOrigin,
  serviceAccessMode,
  serviceAppURL,
  serviceProxyURL
} from '../lib/api';
import { accessModeMeta } from '../lib/icons';
import { useKeyway } from '../lib/store';

const PERM_GLYPH: Record<AccessMode, typeof Lock> = {
  private: Lock,
  lan: Wifi,
  lan_only: Shield,
  public: Globe
};

export function ServiceDetailSheet() {
  const { detailSvc, setDetailSvc, health, settings, setShareSvc, openEditor } = useKeyway();
  const lastRef = useRef<Service | null>(null);
  if (detailSvc) lastRef.current = detailSvc;
  const svc = detailSvc || lastRef.current;
  const close = () => setDetailSvc(null);

  const h = svc ? health[svc.id] : undefined;
  const mode = svc ? serviceAccessMode(svc) : 'private';
  const meta = accessModeMeta(mode);
  const PermIcon = PERM_GLYPH[mode];
  const proxyPath = svc ? serviceProxyURL(svc) : '/';
  const appPath = svc ? serviceAppURL(svc) : '/';
  const pub = publicOrigin(settings);
  const lan = lanOrigin(settings);
  const preferredURL = mode === 'lan_only' && lan ? lan + proxyPath : pub + proxyPath;
  const appFullURL = mode === 'lan_only' && lan ? lan + appPath : pub + appPath;

  const statusText =
    !h || h.status === 'unknown'
      ? '未探测'
      : h.status === 'up'
        ? `在线${h.latency_ms !== undefined ? ` · ${h.latency_ms < 1 ? '<1ms' : `${h.latency_ms}ms`}` : ''}`
        : '离线';
  const statusTone =
    h?.status === 'up'
      ? 'bg-emerald-500/15 text-emerald-700 dark:text-emerald-300'
      : h?.status === 'down'
        ? 'bg-red-500/15 text-red-600 dark:text-red-400'
        : 'bg-[var(--kw-well)] text-[var(--kw-text-2)]';

  return (
    <GlassSheet
      open={Boolean(detailSvc)}
      onOpenChange={(v) => {
        if (!v) close();
      }}
      lead={svc ? <ServiceAvatar svc={svc} size="sm" /> : undefined}
      title={svc?.name || ''}
      subtitle={
        svc
          ? svc.description ||
            (svc.scheme === 'static'
              ? `static://${svc.backend_path || '/'}`
              : `${svc.scheme || 'http'}://${svc.host}:${svc.port}`)
          : ''
      }
      footer={
        svc && (
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-1.5">
            <button
              type="button"
              onClick={() => void copyText(preferredURL, mode === 'lan_only' && lan ? '已复制内网链接' : '已复制公网链接')}
              className="kw-btn-sec h-9 px-3 kw-text-meta"
            >
              <Copy className="h-3.5 w-3.5" />
              <span>复制</span>
            </button>
            <button
              type="button"
              onClick={() => {
                close();
                setTimeout(() => setShareSvc(svc), 240);
              }}
              className="kw-btn-sec h-9 px-3 kw-text-meta"
            >
              <Share2 className="h-3.5 w-3.5" />
              <span>{mode === 'lan_only' ? '内网分享' : '分享'}</span>
            </button>
            <button
              type="button"
              onClick={() => {
                close();
                setTimeout(() => openEditor(svc), 240);
              }}
              className="kw-btn-sec h-9 px-3 kw-text-meta"
            >
              <Pencil className="h-3.5 w-3.5" />
              <span>编辑</span>
            </button>
          </div>
          <div className="flex items-center gap-1.5">
            <a
              href={appPath}
              className="kw-btn-primary h-9 px-3.5 kw-text-meta"
            >
              <Smartphone className="h-3.5 w-3.5" />
              <span>App 壳打开</span>
            </a>
            <a
              href={proxyPath}
              target="_blank"
              rel="noopener noreferrer"
              className="kw-btn-sec h-9 w-9"
              aria-label="新标签页打开"
            >
              <ExternalLink className="h-4 w-4" />
            </a>
          </div>
        </div>
        )
      }
    >
      {svc && (
      <div className="overflow-hidden rounded-[var(--radius-md)] border border-[var(--t-border-subtle)] bg-[var(--t-bg-surface)]">
        <DetailRow
          k="运行状态"
          v={
            <span className={`inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-xs font-medium tabular ${statusTone}`}>
              <span className="h-1.5 w-1.5 rounded-full bg-current" />
              {statusText}
            </span>
          }
        />
        <DetailRow k="延迟趋势" v={<Sparkline history={h?.history} />} />
        <DetailRow
          k="访问权限"
          v={
            <span
              className={`inline-flex h-[24px] items-center gap-1 rounded-full px-2.5 text-xs font-medium leading-none whitespace-nowrap ${meta.toneClass}`}
            >
              <PermIcon className="h-3 w-3 shrink-0" strokeWidth={1.9} />
              <span>{meta.label}</span>
            </span>
          }
        />
        <DetailRow k="独立 App 入口" v={<span className="break-all font-mono text-xs">{appFullURL}</span>} />
        <DetailRow
          k="公网入口"
          v={
            mode === 'lan_only' ? (
              <span className="kw-text-meta text-[var(--kw-text-3)]">已禁止通过公网域名访问</span>
            ) : (
              <span className="break-all font-mono text-xs">{pub + proxyPath}</span>
            )
          }
        />
        {lan && <DetailRow k="内网入口" v={<span className="break-all font-mono text-xs">{lan + proxyPath}</span>} />}
        <DetailRow
          k="后端目标"
          v={
            <span className="break-all font-mono text-xs">
              {svc.scheme === 'static'
                ? `static://${svc.backend_path || '/'}`
                : `${svc.scheme || 'http'}://${svc.host}:${svc.port}${svc.backend_path || ''}`}
            </span>
          }
        />
        <DetailRow k="分类" v={svc.category || '未分类'} />
        <DetailRow k="WebSocket" v={svc.websocket ? '允许升级' : '关闭'} />
        <DetailRow k="健康探测" v={svc.health_path ? `HTTP GET ${svc.health_path}` : 'TCP 端口探测'} />
        <DetailRow k="带宽上限" v={svc.bw_limit && svc.bw_limit > 0 ? fmtRate(svc.bw_limit) : '不限速'} />
        {svc.root_paths && svc.root_paths.length > 0 && (
          <DetailRow k="根路径直通" v={<span className="font-mono text-xs">{svc.root_paths.join(', ')}</span>} />
        )}
        {h?.status === 'down' && h.error && (
          <DetailRow k="最近错误" v={<span className="break-all font-mono text-xs text-red-500">{h.error}</span>} />
        )}
      </div>
      )}
    </GlassSheet>
  );
}

function DetailRow({ k, v }: { k: string; v: React.ReactNode }) {
  return (
    <div className="flex items-start justify-between gap-4 border-b border-[var(--kw-hairline)] px-4 py-3 last:border-b-0">
      <span className="shrink-0 kw-text-meta text-[var(--kw-text-2)]">{k}</span>
      <span className="min-w-0 text-right kw-text-meta text-[var(--kw-text)]">{v}</span>
    </div>
  );
}

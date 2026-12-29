import { Copy, ExternalLink, RotateCcw, Trash2 } from 'lucide-react';
import { copyText } from '../../lib/api';
import { CAP_LABELS, formatExpiryShort, formatUsage } from '../../lib/shares';
import type { Service, ShareLink } from '../../lib/types';
import { GlassSheet } from '../ui/GlassSheet';
import { ShareLeadIcon } from './ShareLeadIcon';

export interface ShareMetaSummary {
  svc?: Service;
  targetDesc: string;
  title: string;
}

export interface ShareResolvedURLs {
  primary: string;
  lan: string;
}

export function ShareInspectSheet({
  share,
  meta,
  urls,
  onClose,
  onRemint,
  onRevoke
}: {
  share: ShareLink | null;
  meta: ShareMetaSummary | null;
  urls: ShareResolvedURLs | null;
  onClose: () => void;
  onRemint: (share: ShareLink) => void;
  onRevoke: (share: ShareLink, title: string) => void;
}) {
  return (
    <GlassSheet
      open={Boolean(share)}
      onOpenChange={(v) => {
        if (!v) onClose();
      }}
      lead={share ? <ShareLeadIcon share={share} service={meta?.svc} /> : undefined}
      title={meta?.title || '分享详情'}
      subtitle={
        share?.network === 'lan'
          ? '仅限内网 / 组网环境访问（公网请求将返回 403）'
          : '公网与内网均可通过独立代理链接访问'
      }
      maxWidthClass="max-w-[var(--kw-modal-w-sm)]"
      footer={
        share && meta && urls ? (
          <div className="flex items-center gap-2">
            {urls.primary ? (
              <>
                <button
                  type="button"
                  onClick={() => void copyText(urls.primary, '已复制分享链接')}
                  className="kw-btn-primary h-11 flex-1 rounded-full text-sm"
                >
                  <Copy className="h-4 w-4" />
                  <span>复制链接</span>
                </button>
                <a
                  href={urls.primary}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="kw-btn-sec h-11 rounded-full px-4 text-sm"
                >
                  <ExternalLink className="h-4 w-4" />
                  <span>打开</span>
                </a>
              </>
            ) : (
              <button
                type="button"
                onClick={() => onRemint(share)}
                className="kw-btn-primary h-11 flex-1 rounded-full text-sm"
              >
                <RotateCcw className="h-4 w-4" />
                <span>按同目标重新生成</span>
              </button>
            )}
            <button
              type="button"
              onClick={() => onRevoke(share, meta.title)}
              aria-label="吊销该分享"
              title="吊销该分享"
              className="kw-btn-danger h-11 w-11 shrink-0 rounded-full"
            >
              <Trash2 className="h-4 w-4" />
            </button>
          </div>
        ) : undefined
      }
    >
      {share && meta && urls && (
        <div className="space-y-4">
          {urls.primary && (
            <div className="flex flex-col items-center gap-2 rounded-[var(--radius-md)] bg-[var(--color-bg-subtle)] p-4">
              <img
                src={`/_/api/system/qr?url=${encodeURIComponent(urls.primary)}`}
                alt={`分享链接二维码：${meta.title}`}
                width={176}
                height={176}
                className="h-44 w-44 rounded-[var(--radius-sm)] bg-white p-2 shadow-[var(--shadow-sm)]"
              />
              <span className="text-xs text-[var(--color-text-secondary)]">
                {share.network === 'lan'
                  ? '二维码对应下方内网链接（需同局域网扫码）'
                  : '二维码对应下方对外入口链接，手机扫码直达'}
              </span>
            </div>
          )}

          <div className="divide-y divide-[var(--color-border-subtle)] overflow-hidden rounded-[var(--radius-md)] border border-[var(--color-border-subtle)] bg-[var(--color-bg-surface)] text-xs">
            <div className="space-y-1 px-3.5 py-2.5">
              <div className="text-[var(--color-text-muted)]">对外入口</div>
              <div className="break-all font-mono font-medium text-[var(--color-text-primary)]">
                {urls.primary || '随机密链（基于安全原则仅创建时展示一次，忘记可点击下方重新生成）'}
              </div>
            </div>
            {urls.lan && urls.lan !== urls.primary && (
              <div className="flex items-center justify-between gap-2 px-3.5 py-2.5">
                <div className="min-w-0">
                  <div className="text-[var(--color-text-muted)]">内网直连入口</div>
                  <div className="mt-0.5 break-all font-mono text-[var(--color-text-secondary)]">
                    {urls.lan}
                  </div>
                </div>
                <button
                  type="button"
                  onClick={() => void copyText(urls.lan, '已复制内网分享链接')}
                  className="kw-btn-sec h-8 shrink-0 rounded-full px-2.5 text-xs"
                >
                  复制
                </button>
              </div>
            )}
            <div className="space-y-1 px-3.5 py-2.5">
              <div className="text-[var(--color-text-muted)]">完整代理目标</div>
              <div className="break-all font-mono text-[var(--color-text-primary)]">
                {meta.targetDesc || '—'}
              </div>
            </div>
            <div className="flex items-center justify-between gap-3 px-3.5 py-2.5">
              <span className="text-[var(--color-text-muted)]">策略与权限</span>
              <span className="font-medium text-[var(--color-text-primary)]">
                {share.network === 'lan' ? '仅限内网' : '公网'} ·{' '}
                {share.has_passcode ? '口令保护' : share.slug ? '直达短链' : '随机密链'} ·{' '}
                {CAP_LABELS[share.capability] || '只读'}
              </span>
            </div>
            <div className="flex items-center justify-between gap-3 px-3.5 py-2.5 tabular">
              <span className="text-[var(--color-text-muted)]">访问计数 / 有效期</span>
              <span className="font-mono text-[var(--color-text-primary)]">
                {formatUsage(share)} · {formatExpiryShort(share.expires_at)}
              </span>
            </div>
          </div>
        </div>
      )}
    </GlassSheet>
  );
}

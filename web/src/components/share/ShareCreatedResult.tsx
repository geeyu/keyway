import { Check, ExternalLink, Lock, QrCode, Share } from 'lucide-react';
import { copyText } from '../../lib/api';
import type { ShareNetwork } from '../../lib/types';

export interface CreatedShareResult {
  share_url: string;
  public_url?: string;
  lan_url?: string;
  passcode?: string;
  network: ShareNetwork;
  scope: string;
  ttlLabel: string;
}

export function ShareCreatedResult({
  result,
  showQR,
  onToggleQR,
  canNativeShare,
  onNativeShare,
  onClose
}: {
  result: CreatedShareResult;
  showQR: boolean;
  onToggleQR: () => void;
  canNativeShare: boolean;
  onNativeShare: () => void;
  onClose: () => void;
}) {
  return (
    <div className="space-y-4">
      <div className="space-y-3 rounded-[var(--radius-md)] border border-emerald-600/25 bg-[var(--color-accent-ok-soft)] p-4">
        <div className="flex items-center justify-between gap-3">
          <span className="inline-flex min-w-0 items-center gap-1.5 kw-text-meta font-semibold text-[var(--color-accent-ok)]">
            <Check className="h-4 w-4 shrink-0" />
            <span className="truncate">
              {result.network === 'lan'
                ? '仅内网链接已就绪并自动复制'
                : '分享链接已就绪并自动复制'}
            </span>
          </span>
          <button
            type="button"
            onClick={onToggleQR}
            className="inline-flex h-10 shrink-0 cursor-pointer items-center gap-1 whitespace-nowrap rounded-full bg-[var(--color-bg-surface)] px-3 text-xs font-medium text-[var(--color-text-primary)] shadow-[var(--shadow-sm)] md:h-7"
          >
            <QrCode className="h-3.5 w-3.5 shrink-0" />
            <span>{showQR ? '收起二维码' : '展开二维码'}</span>
          </button>
        </div>

        <code className="block break-all rounded-[var(--radius-sm)] bg-[var(--color-bg-surface)] px-3 py-2 font-mono text-xs text-[var(--color-text-primary)]">
          {result.share_url}
        </code>

        {showQR && (
          <div className="flex flex-col items-center gap-2 rounded-[var(--radius-sm)] bg-[var(--color-bg-surface)] p-3.5">
            <img
              src={`/_/api/system/qr?url=${encodeURIComponent(result.share_url)}`}
              alt="新生成的分享二维码"
              width={168}
              height={168}
              className="h-42 w-42 rounded-[var(--radius-xs)] bg-white"
            />
            <span className="text-xs text-[var(--color-text-secondary)]">
              {result.network === 'lan'
                ? '二维码对应上方内网链接（需同局域网扫码）'
                : '二维码对应上方主分享链接，手机扫码直达'}
            </span>
          </div>
        )}

        {result.lan_url && result.lan_url !== result.share_url && (
          <div className="flex items-center justify-between gap-2 rounded-[var(--radius-sm)] bg-[var(--color-bg-surface)] px-3 py-2 text-xs">
            <span className="truncate font-mono text-[var(--color-text-secondary)]">
              内网备链：{result.lan_url}
            </span>
            <button
              type="button"
              onClick={() => void copyText(result.lan_url!, '已复制内网分享链接')}
              className="shrink-0 cursor-pointer font-medium text-[var(--color-accent-primary)]"
            >
              复制
            </button>
          </div>
        )}

        {result.passcode && (
          <div className="flex items-center justify-between gap-2 rounded-[var(--radius-sm)] bg-[var(--color-bg-surface)] px-3 py-2 text-xs">
            <span className="flex items-center gap-1.5 font-medium text-[var(--color-text-primary)]">
              <Lock className="h-3.5 w-3.5 text-[var(--color-accent-warn)]" />
              <span>访问口令：</span>
              <code className="font-mono text-sm font-bold tracking-wider">{result.passcode}</code>
            </span>
            <button
              type="button"
              onClick={() => void copyText(result.passcode!, '已复制访问口令')}
              className="shrink-0 cursor-pointer font-medium text-[var(--color-accent-primary)]"
            >
              复制口令
            </button>
          </div>
        )}
      </div>

      <div className="flex items-center gap-2">
        <a
          href={result.share_url}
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
            onClick={onNativeShare}
            className="kw-btn-sec h-10 rounded-full px-4 text-sm"
          >
            <Share className="h-4 w-4" />
            <span>系统分享</span>
          </button>
        )}
        <button
          type="button"
          onClick={onClose}
          className="kw-btn-ghost h-10 rounded-full px-3.5 text-sm"
        >
          完成
        </button>
      </div>
    </div>
  );
}

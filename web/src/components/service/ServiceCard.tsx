import { useRef } from 'react';
import { Copy, MoreHorizontal, Share2 } from 'lucide-react';
import { copyText, serviceAccessMode, servicePreferredURL, serviceProxyURL } from '../../lib/api';
import { triggerHaptic } from '../../lib/haptics';
import type { HealthState, Service } from '../../lib/types';
import { ServiceAvatar } from './ServiceAvatar';
import { AccessModeBadge, HealthStatusBadge } from './ServiceBadges';

export function ServiceCard({
  svc,
  health,
  settings,
  onOpen,
  onShare,
  onMore
}: {
  svc: Service;
  health?: HealthState;
  settings: { public_origin?: string };
  onOpen: () => void;
  onShare: () => void;
  onMore: () => void;
}) {
  const holdTimer = useRef<number | null>(null);
  const longPressed = useRef(false);

  const mode = serviceAccessMode(svc);
  const proxyPath = serviceProxyURL(svc);
  const preferredURL = servicePreferredURL(svc, settings);

  const startHold = () => {
    longPressed.current = false;
    holdTimer.current = window.setTimeout(() => {
      longPressed.current = true;
      triggerHaptic('medium');
      onMore();
    }, 460);
  };

  const cancelHold = () => {
    if (holdTimer.current !== null) {
      clearTimeout(holdTimer.current);
      holdTimer.current = null;
    }
  };

  const handleOpen = () => {
    if (longPressed.current) {
      longPressed.current = false;
      return;
    }
    onOpen();
  };

  return (
    <article
      onContextMenu={(e) => {
        e.preventDefault();
        onMore();
      }}
      className="kw-card-interactive group relative flex flex-col justify-between rounded-[var(--radius-md)] p-4"
    >
      {/* Top Row: Full-width Semantic Open Button (zero right-side icons competing with service name & path) */}
      <button
        type="button"
        onTouchStart={startHold}
        onTouchEnd={cancelHold}
        onTouchMove={cancelHold}
        onTouchCancel={cancelHold}
        onClick={handleOpen}
        aria-label={`打开应用 ${svc.name}`}
        className="kw-stretched-trigger flex w-full min-w-0 cursor-pointer items-center gap-3 text-left"
      >
        <ServiceAvatar svc={svc} size="md" />
        <div className="min-w-0 flex-1">
          <div className="truncate text-sm font-semibold tracking-tight text-[var(--color-text-primary)] transition-colors group-hover:text-[var(--color-accent-primary)]">
            {svc.name}
          </div>
          <div className="mt-0.5 truncate font-mono text-xs text-[var(--color-text-muted)]">
            {proxyPath}
          </div>
        </div>
      </button>

      {/* Description: Uniform 2-line block prevents awkward single-line truncation */}
      <p className="kw-card-desc mt-3 kw-text-meta text-[var(--color-text-secondary)]">
        {svc.description ||
          (svc.scheme === 'static' ? `静态托管 · ${svc.backend_path || '/'}` : `${svc.host}:${svc.port}`)}
      </p>

      {/* Footer: Left = Status + Access Strategy, Right = Always-accessible Copy & More */}
      <div className="mt-3.5 flex items-center justify-between gap-2 border-t border-[var(--color-border-subtle)] pt-3">
        <div className="flex min-w-0 items-center gap-1.5">
          <HealthStatusBadge health={health} compact />
          <AccessModeBadge mode={mode} size="xs" />
        </div>

        <div className="relative z-10 flex shrink-0 items-center gap-0.5">
          <button
            type="button"
            onClick={() => void copyText(preferredURL, `已复制 ${svc.name} 链接`)}
            aria-label={`复制 ${svc.name} 访问地址`}
            title="复制访问链接"
            className="kw-btn-ghost h-8 w-8 rounded-full opacity-75 transition-opacity group-hover:opacity-100"
          >
            <Copy className="h-3.5 w-3.5" />
          </button>
          <button
            type="button"
            onClick={onShare}
            aria-label={`对外分享 ${svc.name}`}
            title="对外分享 /s/"
            className="kw-btn-ghost h-8 w-8 rounded-full opacity-75 transition-opacity group-hover:opacity-100"
          >
            <Share2 className="h-3.5 w-3.5" />
          </button>
          <button
            type="button"
            onClick={onMore}
            aria-label={`${svc.name} 更多操作`}
            title="服务管理"
            className="kw-btn-ghost h-8 w-8 rounded-full opacity-80 transition-opacity group-hover:opacity-100"
          >
            <MoreHorizontal className="h-4 w-4" />
          </button>
        </div>
      </div>
    </article>
  );
}

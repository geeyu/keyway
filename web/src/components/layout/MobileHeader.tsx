import { Bell, Plus, Search } from 'lucide-react';
import { triggerHaptic } from '../../lib/haptics';
import { useGatewayData, useNavigation, useOverlayActions, useTelemetry } from '../../lib/store';
import { KeywayMark } from './KeywayMark';

/**
 * Keyway v4.0 Mobile Header:
 * All touch buttons strictly enforce >= 44x44px (h-11 w-11) per Craft Floor & ui-gate render check.
 * Caps right-side actions at <= 3 buttons on 375px so title + live status pill never squeeze.
 */
export function MobileHeader({ onOpenPush }: { onOpenPush: () => void }) {
  const { tab, setTab } = useNavigation();
  const { services, activeSharesCount, pushSubscribed } = useGatewayData();
  const { health } = useTelemetry();
  const { openEditor, openNewShare, setCmdOpen } = useOverlayActions();

  const total = services.length;
  const up = services.filter((s) => health[s.id]?.status === 'up').length;
  const down = services.filter((s) => health[s.id]?.status === 'down').length;

  const title =
    tab === 'apps'
      ? '应用'
      : tab === 'shares'
        ? '分享'
        : tab === 'pulse'
          ? '动态'
          : tab === 'logs'
            ? '日志'
            : '我的';

  return (
    <header
      className="kw-glass-topbar relative z-30 shrink-0 lg:hidden"
      style={{ paddingTop: 'env(safe-area-inset-top, 0px)' }}
    >
      <div className="flex h-[var(--size-topbar)] items-center justify-between gap-2 px-3">
        <div className="flex min-w-0 items-center gap-2">
          <button
            type="button"
            onClick={() => setTab('apps')}
            aria-label="返回首页"
            className="inline-flex h-11 w-11 shrink-0 items-center justify-center rounded-full"
          >
            <KeywayMark className="h-8 w-8" />
          </button>
          <span className="shrink-0 text-base font-semibold leading-none tracking-tight text-[var(--color-text-primary)]">
            {title}
          </span>
          {(tab === 'apps' || tab === 'pulse') && total > 0 && (
            <span
              className={`inline-flex shrink-0 items-center gap-1.5 rounded-full border px-2.5 py-0.5 font-mono text-xs font-semibold tabular ${
                down > 0
                  ? 'border-red-600/30 bg-[var(--color-accent-danger-soft)] text-[var(--color-accent-danger)]'
                  : 'border-emerald-700/25 bg-[var(--color-accent-ok-soft)] text-[var(--color-accent-ok)]'
              }`}
            >
              <span
                className={`h-1.5 w-1.5 rounded-full ${down > 0 ? 'bg-red-600' : 'bg-emerald-600'}`}
              />
              {down > 0 ? `${down} 项离线` : `${up}/${total} 在线`}
            </span>
          )}
          {tab === 'shares' && activeSharesCount > 0 && (
            <span className="inline-flex shrink-0 items-center gap-1 rounded-full border border-[var(--color-border-subtle)] bg-[var(--color-accent-primary-soft)] px-2.5 py-0.5 font-mono text-xs font-semibold text-[var(--color-accent-primary)] tabular">
              {activeSharesCount} 条生效
            </span>
          )}
        </div>

        <div className="flex shrink-0 items-center gap-1.5">
          {(tab === 'apps' || tab === 'shares' || tab === 'logs') && (
            <button
              type="button"
              onClick={() => {
                triggerHaptic('selection');
                setCmdOpen(true);
              }}
              aria-label="快速搜索"
              className="kw-btn-sec h-11 w-11 rounded-full"
            >
              <Search className="h-4 w-4" strokeWidth={1.8} />
            </button>
          )}
          <button
            type="button"
            onClick={() => {
              triggerHaptic('selection');
              onOpenPush();
            }}
            aria-label="系统推送通知"
            className="kw-btn-sec relative h-11 w-11 rounded-full"
          >
            <Bell className="h-4 w-4" strokeWidth={1.8} />
            {pushSubscribed && (
              <span className="absolute top-2 right-2 h-2 w-2 rounded-full bg-emerald-600" />
            )}
          </button>
          {tab === 'apps' && (
            <button
              type="button"
              onClick={() => {
                triggerHaptic('selection');
                openEditor(null);
              }}
              aria-label="添加应用"
              className="kw-btn-primary h-11 w-11 rounded-full"
            >
              <Plus className="h-4.5 w-4.5" strokeWidth={2.3} />
            </button>
          )}
          {tab === 'shares' && (
            <button
              type="button"
              onClick={() => {
                triggerHaptic('selection');
                openNewShare();
              }}
              aria-label="新建对外分享"
              className="kw-btn-primary h-11 w-11 rounded-full"
            >
              <Plus className="h-4.5 w-4.5" strokeWidth={2.3} />
            </button>
          )}
        </div>
      </div>
    </header>
  );
}

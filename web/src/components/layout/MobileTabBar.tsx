import { Activity, LayoutGrid, ScrollText, Share2, UserRound } from 'lucide-react';
import { triggerHaptic } from '../../lib/haptics';
import { useGatewayData, useNavigation, useTelemetry } from '../../lib/store';
import type { TabKey } from '../../lib/types';

const TABS: { key: TabKey; label: string; Icon: typeof LayoutGrid }[] = [
  { key: 'apps', label: '应用', Icon: LayoutGrid },
  { key: 'shares', label: '分享', Icon: Share2 },
  { key: 'pulse', label: '动态', Icon: Activity },
  { key: 'logs', label: '日志', Icon: ScrollText },
  { key: 'me', label: '我的', Icon: UserRound }
];

/**
 * Keyway v4.0 Flush Mobile Bottom Tab Bar (56px height, solid white surface, 44px+ touch targets).
 */
export function MobileTabBar() {
  const { tab, setTab } = useNavigation();
  const { services } = useGatewayData();
  const { health } = useTelemetry();
  const downCount = services.filter((s) => health[s.id]?.status === 'down').length;

  return (
    <nav
      aria-label="底部导航"
      className="kw-glass-tabbar fixed inset-x-0 bottom-0 z-40 lg:hidden"
      style={{ paddingBottom: 'env(safe-area-inset-bottom, 0px)' }}
    >
      <div className="grid h-[var(--size-tabbar)] grid-cols-5 px-1.5">
        {TABS.map(({ key, label, Icon }) => {
          const active = tab === key;
          return (
            <button
              key={key}
              type="button"
              onClick={() => {
                if (!active) triggerHaptic('selection');
                setTab(key);
              }}
              aria-current={active ? 'page' : undefined}
              className={`relative flex min-h-11 flex-col items-center justify-center gap-0.5 rounded-full text-xs transition-colors ${
                active
                  ? 'font-semibold text-[var(--color-accent-primary)]'
                  : 'font-normal text-[var(--color-text-muted)]'
              }`}
            >
              <span
                className={`relative inline-flex h-7 w-11 items-center justify-center rounded-full transition-colors ${
                  active ? 'bg-[var(--color-accent-primary-soft)]' : ''
                }`}
              >
                <Icon className="h-4.5 w-4.5" strokeWidth={active ? 2.15 : 1.75} />
                {key === 'pulse' && downCount > 0 && (
                  <span className="absolute top-0.5 right-2.5 h-2 w-2 rounded-full bg-amber-600 ring-2 ring-white" />
                )}
              </span>
              <span className="leading-none">{label}</span>
            </button>
          );
        })}
      </div>
    </nav>
  );
}

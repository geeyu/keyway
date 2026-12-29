import {
  Activity,
  Command,
  LayoutGrid,
  PanelLeftClose,
  PanelLeftOpen,
  ScrollText,
  Search,
  Share2,
  Smartphone,
  UserRound,
  X
} from 'lucide-react';
import { boot, firstChar } from '../../lib/api';
import { useGatewayData, useNavigation, useOverlayActions, useTelemetry } from '../../lib/store';
import type { TabKey } from '../../lib/types';
import { KeywayMark } from './KeywayMark';
import { ServiceAvatar } from '../service/ServiceAvatar';

const NAV_ITEMS: { key: TabKey; label: string; Icon: typeof LayoutGrid }[] = [
  { key: 'apps', label: '应用', Icon: LayoutGrid },
  { key: 'shares', label: '分享', Icon: Share2 },
  { key: 'pulse', label: '动态', Icon: Activity },
  { key: 'logs', label: '日志', Icon: ScrollText },
  { key: 'me', label: '我的', Icon: UserRound }
];

/**
 * Keyway v4.0 De-duplicated Desktop Sidebar:
 * - Overview mode (!inApp): Focused 224px recessed chrome rail with 4 primary nav items
 *   and keep-alive open sessions ONLY (eliminates duplicate 8-item service list).
 * - Workspace mode (inApp): Auto-collapses to 60px Optical Glass App Dock Rail for 1-click switching.
 */
export function DesktopSidebar({
  compact = false,
  onToggleCompact
}: {
  compact?: boolean;
  onToggleCompact?: () => void;
}) {
  const { tab, setTab, activeServiceId, openServiceIds, openApp, closeSession } = useNavigation();
  const { services, activeSharesCount, settings } = useGatewayData();
  const { health } = useTelemetry();
  const { setCmdOpen, setInstallOpen } = useOverlayActions();

  const total = services.length;
  const down = services.filter((s) => health[s.id]?.status === 'down').length;
  const title = settings.site_title || boot.site_title || 'Keyway';
  const inApp = Boolean(activeServiceId);
  const openServices = openServiceIds
    .map((id) => services.find((s) => s.id === id))
    .filter((s): s is NonNullable<typeof s> => Boolean(s));

  if (compact) {
    return (
      <aside className="kw-glass-sidebar hidden lg:fixed lg:inset-y-0 lg:left-0 lg:z-30 lg:flex lg:w-[var(--size-rail)] lg:flex-col lg:items-center lg:overflow-hidden lg:py-3">
        <button
          type="button"
          onClick={() => setTab('apps')}
          title={`${title} · 返回应用总览`}
          aria-label="Keyway 首页"
          className="cursor-pointer transition-opacity hover:opacity-85"
        >
          <KeywayMark className="h-8 w-8" />
        </button>

        <nav aria-label="主导航" className="mt-4 flex flex-col items-center gap-1">
          {NAV_ITEMS.map(({ key, label, Icon }) => {
            const active = !activeServiceId && tab === key;
            return (
              <button
                key={key}
                type="button"
                onClick={() => setTab(key)}
                title={label}
                aria-label={label}
                aria-current={active ? 'page' : undefined}
                className={`relative flex h-9 w-9 cursor-pointer items-center justify-center rounded-full border transition-colors ${
                  active
                    ? 'kw-nav-item-active text-[var(--color-text-primary)]'
                    : 'border-transparent text-[var(--color-text-muted)] hover:bg-[var(--color-bg-hover)] hover:text-[var(--color-text-primary)]'
                }`}
              >
                <Icon className="h-4 w-4" strokeWidth={active ? 2 : 1.75} />
              </button>
            );
          })}
        </nav>

        {services.length > 0 && (
          <div className="no-scrollbar mt-3 flex min-h-0 w-full flex-1 flex-col items-center gap-1.5 overflow-y-auto border-t border-[var(--color-border-subtle)] pt-3">
            {services.map((svc) => {
              const isActive = activeServiceId === svc.id;
              const h = health[svc.id];
              const isUp = h?.status === 'up';
              const isDown = h?.status === 'down';
              return (
                <button
                  key={svc.id}
                  type="button"
                  onClick={() => openApp(svc)}
                  title={`${svc.name} (${isUp ? '在线' : isDown ? '离线' : '待测'})`}
                  aria-label={`切换到 ${svc.name}`}
                  aria-current={isActive ? 'page' : undefined}
                  className={`relative flex h-9 w-9 shrink-0 cursor-pointer items-center justify-center rounded-[var(--radius-md)] border transition-colors ${
                    isActive
                      ? 'border-[var(--color-border-strong)] bg-[var(--color-bg-surface)] shadow-xs'
                      : 'border-transparent hover:bg-[var(--color-bg-hover)]'
                  }`}
                >
                  <ServiceAvatar svc={svc} size="xs" />
                  <span
                    className={`absolute right-0.5 bottom-0.5 h-2 w-2 rounded-full ring-2 ring-white ${
                      isUp ? 'bg-emerald-600' : isDown ? 'bg-red-600' : 'bg-slate-400'
                    }`}
                  />
                </button>
              );
            })}
          </div>
        )}

        <div className="mt-auto flex shrink-0 flex-col items-center gap-1 border-t border-[var(--color-border-subtle)] pt-2.5">
          <button
            type="button"
            onClick={() => setCmdOpen(true)}
            title="快速跳转 (⌘K)"
            aria-label="快速跳转"
            className="kw-btn-ghost h-8 w-8"
          >
            <Search className="h-4 w-4" strokeWidth={1.8} />
          </button>
          {onToggleCompact && (
            <button
              type="button"
              onClick={onToggleCompact}
              title="展开侧边栏"
              aria-label="展开侧边栏"
              className="kw-btn-ghost h-8 w-8"
            >
              <PanelLeftOpen className="h-4 w-4" strokeWidth={1.8} />
            </button>
          )}
        </div>
      </aside>
    );
  }

  return (
    <aside className="kw-glass-sidebar kw-scroll-clean hidden lg:fixed lg:inset-y-0 lg:left-0 lg:z-30 lg:flex lg:w-[var(--size-sidebar)] lg:flex-col lg:overflow-x-hidden lg:overflow-y-auto lg:px-3 lg:py-4">
      {/* Brand Header */}
      <div className="flex items-center justify-between gap-2 px-1">
        <button
          type="button"
          onClick={() => setTab('apps')}
          className="flex min-w-0 flex-1 cursor-pointer items-center gap-2.5 rounded-[var(--radius-md)] px-1.5 py-1.5 text-left transition-colors hover:bg-[var(--color-bg-hover)]"
        >
          <KeywayMark className="h-8 w-8" />
          <div className="min-w-0 flex-1">
            <div className="truncate text-sm font-semibold leading-tight tracking-tight text-[var(--color-text-primary)]">
              {title}
            </div>
            <div className="mt-0.5 truncate font-mono text-xs text-[var(--color-text-muted)] tabular">
              :{boot.port} · {boot.version.split('-')[0]}
            </div>
          </div>
        </button>

        {inApp && onToggleCompact && (
          <button
            type="button"
            onClick={onToggleCompact}
            title="收起为图标轨道"
            aria-label="收起为图标轨道"
            className="kw-btn-ghost h-8 w-8 shrink-0"
          >
            <PanelLeftClose className="h-4 w-4" strokeWidth={1.8} />
          </button>
        )}
      </div>

      {/* Primary Navigation */}
      <nav aria-label="主导航" className="mt-5 flex shrink-0 flex-col gap-1">
        {NAV_ITEMS.map(({ key, label, Icon }) => {
          const active = !activeServiceId && tab === key;
          return (
            <button
              key={key}
              type="button"
              onClick={() => setTab(key)}
              aria-current={active ? 'page' : undefined}
              className={`flex h-10 w-full cursor-pointer items-center justify-between gap-2 rounded-[var(--radius-sm)] border px-3 text-left text-sm whitespace-nowrap transition-colors ${
                active
                  ? 'kw-nav-item-active font-semibold text-[var(--color-text-primary)]'
                  : 'border-transparent font-medium text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-hover)] hover:text-[var(--color-text-primary)]'
              }`}
            >
              <span className="flex items-center gap-2.5">
                <Icon className="h-4 w-4 shrink-0" strokeWidth={active ? 2 : 1.75} />
                <span>{label}</span>
              </span>
              {key === 'apps' && total > 0 && (
                <span className="font-mono text-xs text-[var(--color-text-muted)] tabular">{total}</span>
              )}
              {key === 'shares' && activeSharesCount > 0 && (
                <span className="font-mono text-xs text-[var(--color-text-muted)] tabular">
                  {activeSharesCount}
                </span>
              )}
              {key === 'pulse' && down > 0 && (
                <span className="rounded-full bg-[var(--color-accent-danger-soft)] px-2 py-0.5 font-mono text-xs font-semibold leading-none text-[var(--color-accent-danger)] tabular">
                  {down}
                </span>
              )}
            </button>
          );
        })}
      </nav>

      {/* Active Keep-Alive Workspace Sessions (only shown when user has opened an app) */}
      {openServices.length > 0 && (
        <div className="mt-5 flex min-h-0 flex-1 flex-col border-t border-[var(--color-border-subtle)] pt-4">
          <div className="mb-2 flex items-center justify-between px-2 text-xs font-medium text-[var(--color-text-muted)]">
            <span>保活工作台</span>
            <span className="font-mono tabular">{openServices.length}</span>
          </div>
          <div className="kw-scroll-clean flex-1 space-y-1 overflow-y-auto">
            {openServices.map((svc) => {
              const isActive = activeServiceId === svc.id;
              const h = health[svc.id];
              const isUp = h?.status === 'up';
              const isDown = h?.status === 'down';
              return (
                <div
                  key={svc.id}
                  className={`group flex h-9 w-full items-center gap-1 rounded-[var(--radius-sm)] border pr-1 pl-2 transition-colors ${
                    isActive
                      ? 'kw-nav-item-active font-semibold text-[var(--color-text-primary)]'
                      : 'border-transparent font-medium text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-hover)] hover:text-[var(--color-text-primary)]'
                  }`}
                >
                  <button
                    type="button"
                    onClick={() => openApp(svc)}
                    aria-current={isActive ? 'page' : undefined}
                    className="flex h-full min-w-0 flex-1 cursor-pointer items-center gap-2.5 text-left"
                  >
                    <ServiceAvatar svc={svc} size="xs" />
                    <span className="min-w-0 flex-1 truncate kw-text-meta">{svc.name}</span>
                    <span
                      className={`h-1.5 w-1.5 shrink-0 rounded-full ${
                        isUp ? 'bg-emerald-600' : isDown ? 'bg-red-600' : 'bg-slate-400'
                      }`}
                    />
                  </button>
                  <button
                    type="button"
                    onClick={() => closeSession(svc.id)}
                    title={`关闭「${svc.name}」工作台会话`}
                    aria-label={`关闭 ${svc.name} 会话`}
                    className="flex h-6 w-6 shrink-0 cursor-pointer items-center justify-center rounded-full text-[var(--color-text-muted)] opacity-60 transition-opacity hover:bg-[var(--color-bg-surface)] hover:text-[var(--color-text-primary)] hover:opacity-100 focus-visible:opacity-100 group-hover:opacity-100"
                  >
                    <X className="h-3 w-3" />
                  </button>
                </div>
              );
            })}
          </div>
        </div>
      )}

      {/* Bottom Shortcuts & Account */}
      <div className="mt-auto shrink-0 space-y-2 border-t border-[var(--color-border-subtle)] pt-3">
        <button
          type="button"
          onClick={() => setCmdOpen(true)}
          className="flex h-8 w-full cursor-pointer items-center justify-between gap-2 rounded-[var(--radius-sm)] px-2.5 text-left kw-text-meta font-medium text-[var(--color-text-secondary)] transition-colors hover:bg-[var(--color-bg-hover)] hover:text-[var(--color-text-primary)]"
        >
          <span className="flex items-center gap-2">
            <Command className="h-3.5 w-3.5 shrink-0 text-[var(--color-text-muted)]" />
            <span>快捷面板</span>
          </span>
          <span className="font-mono text-xs text-[var(--color-text-muted)]">⌘K</span>
        </button>

        <button
          type="button"
          onClick={() => setInstallOpen(true)}
          className="flex h-8 w-full cursor-pointer items-center gap-2 rounded-[var(--radius-sm)] px-2.5 text-left kw-text-meta font-medium text-[var(--color-text-secondary)] transition-colors hover:bg-[var(--color-bg-hover)] hover:text-[var(--color-text-primary)]"
        >
          <Smartphone className="h-3.5 w-3.5 shrink-0 text-[var(--color-text-muted)]" strokeWidth={1.75} />
          <span>装到手机桌面</span>
        </button>

        <div className="kw-surface flex items-center gap-2.5 rounded-[var(--radius-md)] px-2.5 py-2">
          <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-[var(--radius-sm)] bg-[var(--color-ink-bg)] text-xs font-semibold text-[var(--color-text-on-accent)]">
            {firstChar(boot.username)}
          </span>
          <div className="min-w-0 flex-1 leading-tight">
            <div className="truncate kw-text-meta font-semibold text-[var(--color-text-primary)]">
              {boot.username || 'owner'}
            </div>
            <div className="mt-0.5 truncate font-mono text-xs text-[var(--color-text-muted)]">
              2FA 已保护
            </div>
          </div>
        </div>
      </div>
    </aside>
  );
}

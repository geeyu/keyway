import { useEffect, useMemo, useRef, useState } from 'react';
import { Bell, Search, X } from 'lucide-react';
import { useGatewayData, useNavigation, useOverlayActions, useSearch } from '../../lib/store';
import { ServiceAvatar } from '../service/ServiceAvatar';

/**
 * Keyway v4.0 Desktop TopBar:
 * Clean 56px surface bar focused solely on command search (⌘K) and notification bell
 * (no duplicate service online pill competing with the Apps Command Deck).
 */
export function TopBar({ onOpenPush }: { onOpenPush: () => void }) {
  const { tab, openApp } = useNavigation();
  const { searchQuery, setSearchQuery } = useSearch();
  const { services, pushSubscribed } = useGatewayData();
  const { setCmdOpen } = useOverlayActions();

  const [focused, setFocused] = useState(false);
  const boxRef = useRef<HTMLDivElement | null>(null);
  const inputRef = useRef<HTMLInputElement | null>(null);

  const isInlineFilterTab = tab === 'apps' || tab === 'shares' || tab === 'logs';
  const trimmed = searchQuery.trim().toLowerCase();

  const quickMatches = useMemo(() => {
    if (isInlineFilterTab || !trimmed) return [];
    return services
      .filter((s) =>
        [s.name, s.description, s.path, s.category, s.host, String(s.port)]
          .join(' ')
          .toLowerCase()
          .includes(trimmed)
      )
      .slice(0, 6);
  }, [isInlineFilterTab, trimmed, services]);

  const showPopover = !isInlineFilterTab && focused && trimmed.length > 0;

  useEffect(() => {
    if (!showPopover) return;
    const onOutside = (e: MouseEvent) => {
      if (boxRef.current && !boxRef.current.contains(e.target as Node)) {
        setFocused(false);
      }
    };
    document.addEventListener('mousedown', onOutside);
    return () => document.removeEventListener('mousedown', onOutside);
  }, [showPopover]);

  const placeholder =
    tab === 'logs'
      ? '搜索日志 IP、目标或详情…'
      : tab === 'shares'
        ? '搜索分享备注、短名 /s/ 或目标地址…'
        : tab === 'apps'
          ? '搜索应用、路径 /p/ 或端口…'
          : '搜索应用直达…';

  return (
    <header className="kw-glass-topbar sticky top-0 z-20 hidden px-8 lg:block">
      <div className="mx-auto flex h-[var(--size-topbar)] w-full max-w-[var(--size-container-max)] items-center justify-between gap-4">
        {/* Search Input */}
        <div ref={boxRef} className="relative min-w-0 flex-1 max-w-md">
          <Search
            className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-[var(--color-text-muted)]"
            aria-hidden="true"
          />
          <input
            ref={inputRef}
            id="kw-top-search"
            type="search"
            value={searchQuery}
            onFocus={() => setFocused(true)}
            onChange={(e) => setSearchQuery(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Escape') {
                setSearchQuery('');
                inputRef.current?.blur();
                setFocused(false);
              } else if (e.key === 'Enter' && !isInlineFilterTab && quickMatches.length > 0) {
                e.preventDefault();
                const first = quickMatches[0];
                setSearchQuery('');
                setFocused(false);
                openApp(first);
              }
            }}
            placeholder={placeholder}
            aria-label={placeholder}
            autoComplete="off"
            spellCheck={false}
            className="kw-search-input pr-14 pl-9"
          />

          {searchQuery ? (
            <button
              type="button"
              onClick={() => {
                setSearchQuery('');
                inputRef.current?.focus();
              }}
              aria-label="清除搜索"
              className="kw-btn-ghost absolute top-1/2 right-1.5 h-7 w-7 -translate-y-1/2 rounded-full"
            >
              <X className="h-3.5 w-3.5" />
            </button>
          ) : (
            <button
              type="button"
              onClick={() => setCmdOpen(true)}
              title="打开快捷命令面板 (⌘K)"
              aria-label="打开快捷命令面板"
              className="absolute top-1/2 right-2 inline-flex h-6 min-w-7 -translate-y-1/2 cursor-pointer items-center justify-center rounded-full border border-[var(--color-border-subtle)] bg-[var(--color-bg-surface)] px-2 font-mono text-xs leading-none text-[var(--color-text-muted)] shadow-[var(--shadow-sm)] transition-colors hover:border-[var(--color-border-strong)] hover:text-[var(--color-text-primary)]"
            >
              ⌘K
            </button>
          )}

          {showPopover && (
            <div className="kw-popover absolute top-full right-0 left-0 z-40 mt-1.5 overflow-hidden rounded-[var(--radius-md)] p-1">
              {quickMatches.length > 0 ? (
                <>
                  <div className="px-2.5 py-1 text-xs font-medium text-[var(--color-text-muted)]">
                    匹配应用（回车直达）
                  </div>
                  {quickMatches.map((svc) => (
                    <button
                      key={svc.id}
                      type="button"
                      onClick={() => {
                        setSearchQuery('');
                        setFocused(false);
                        openApp(svc);
                      }}
                      className="flex w-full cursor-pointer items-center justify-between gap-2.5 rounded-[var(--radius-sm)] px-2.5 py-2 text-left text-sm transition-colors hover:bg-[var(--color-bg-subtle)]"
                    >
                      <span className="flex min-w-0 items-center gap-2">
                        <ServiceAvatar svc={svc} size="xs" />
                        <span className="truncate font-medium text-[var(--color-text-primary)]">{svc.name}</span>
                      </span>
                      <span className="shrink-0 font-mono text-xs text-[var(--color-text-muted)]">
                        /p{svc.path}/
                      </span>
                    </button>
                  ))}
                </>
              ) : (
                <div className="px-3 py-4 text-center kw-text-meta text-[var(--color-text-muted)]">
                  没有匹配「{searchQuery.trim()}」的应用
                </div>
              )}
            </div>
          )}
        </div>

        {/* Right Push Controls */}
        <div className="flex shrink-0 items-center gap-2">
          <button
            type="button"
            onClick={onOpenPush}
            title="系统推送通知"
            aria-label="系统推送通知"
            className="kw-btn-sec relative h-9 w-9 rounded-full"
          >
            <Bell className="h-4 w-4" strokeWidth={1.75} />
            {pushSubscribed && (
              <span className="absolute top-1.5 right-1.5 h-2 w-2 rounded-full bg-emerald-600" />
            )}
          </button>
        </div>
      </div>
    </header>
  );
}

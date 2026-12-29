import { useEffect, useRef } from 'react';
import { createPortal } from 'react-dom';
import { Command } from 'cmdk';
import {
  Activity,
  Plus,
  RefreshCw,
  ScrollText,
  Search,
  Share2,
  Smartphone,
  UserRound
} from 'lucide-react';
import { AnimatePresence, motion } from 'motion/react';
import { serviceAccessMode } from '../../lib/api';
import { pushEscapeHandler } from '../../lib/escapeStack';
import { accessModeMeta } from '../../lib/icons';
import {
  useGatewayData,
  useNavigation,
  useOverlayActions,
  useOverlayState,
  useTelemetry
} from '../../lib/store';
import { acquireDesktopScrollLock } from '../ui/GlassSheet';
import { ServiceAvatar } from '../service/ServiceAvatar';
import { AccessModeBadge } from '../service/ServiceBadges';

export function CommandPalette() {
  const { cmdOpen } = useOverlayState();
  const { setCmdOpen, openEditor, openNewShare, setInstallOpen } = useOverlayActions();
  const { services } = useGatewayData();
  const { setTab, openApp } = useNavigation();
  const { probeHealth } = useTelemetry();

  const inputRef = useRef<HTMLInputElement | null>(null);
  const panelRef = useRef<HTMLDivElement | null>(null);
  const previousFocusRef = useRef<HTMLElement | null>(null);

  useEffect(() => {
    if (!cmdOpen) return;
    previousFocusRef.current = document.activeElement as HTMLElement | null;
    const releaseScrollLock = acquireDesktopScrollLock();
    const popEscape = pushEscapeHandler(() => setCmdOpen(false));
    const id = window.requestAnimationFrame(() => inputRef.current?.focus());

    const onTab = (e: KeyboardEvent) => {
      if (e.key !== 'Tab') return;
      const panel = panelRef.current;
      if (!panel) return;
      const focusables = Array.from(
        panel.querySelectorAll<HTMLElement>(
          'input:not([disabled]), button:not([disabled]):not([tabindex="-1"]), a[href], [tabindex]:not([tabindex="-1"])'
        )
      ).filter((el) => el.getClientRects().length > 0);
      if (focusables.length === 0) {
        e.preventDefault();
        return;
      }
      const first = focusables[0];
      const last = focusables[focusables.length - 1];
      const active = document.activeElement as HTMLElement | null;
      if (e.shiftKey) {
        if (!active || active === first || !panel.contains(active)) {
          e.preventDefault();
          last.focus();
        }
      } else if (!active || active === last || !panel.contains(active)) {
        e.preventDefault();
        first.focus();
      }
    };
    window.addEventListener('keydown', onTab);

    return () => {
      window.cancelAnimationFrame(id);
      window.removeEventListener('keydown', onTab);
      popEscape();
      releaseScrollLock();
      const prev = previousFocusRef.current;
      const panel = panelRef.current;
      previousFocusRef.current = null;
      if (prev && prev.isConnected) {
        const active = document.activeElement as HTMLElement | null;
        if (!active || active === document.body || (panel && panel.contains(active))) {
          window.requestAnimationFrame(() => {
            if (prev.isConnected) prev.focus({ preventScroll: true });
          });
        }
      }
    };
  }, [cmdOpen, setCmdOpen]);

  const runAndClose = (fn: () => void) => {
    previousFocusRef.current = null;
    setCmdOpen(false);
    setTimeout(fn, 60);
  };

  if (typeof document === 'undefined') return null;

  return createPortal(
    <AnimatePresence>
      {cmdOpen && (
        <div
          className="fixed inset-0 flex items-start justify-center px-4 pt-20 md:pt-24"
          style={{ zIndex: 'var(--z-popover)' }}
          role="dialog"
          aria-modal="true"
          aria-label="快速跳转与命令面板"
        >
          <motion.button
            type="button"
            tabIndex={-1}
            aria-label="关闭命令面板"
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={{ opacity: 0 }}
            transition={{ duration: 0.14 }}
            onClick={() => setCmdOpen(false)}
            className="kw-scrim fixed inset-0 cursor-default border-0 p-0"
          />
          <motion.div
            ref={panelRef}
            initial={{ opacity: 0, scale: 0.98, y: -6 }}
            animate={{ opacity: 1, scale: 1, y: 0 }}
            exit={{ opacity: 0, scale: 0.98, y: -4 }}
            transition={{ duration: 0.15, ease: [0.2, 0, 0, 1] }}
            className="kw-overlay relative z-10 w-full max-w-[var(--kw-modal-w-lg)] overflow-hidden rounded-[var(--radius-lg)]"
          >
            <Command label="快速跳转与命令面板" className="flex flex-col" style={{ maxHeight: '68dvh' }}>
              <div className="flex items-center gap-2.5 border-b border-[var(--color-border-subtle)] px-3.5 py-1.5 md:py-2.5">
                <Search className="h-4 w-4 shrink-0 text-[var(--color-text-muted)]" />
                <Command.Input
                  ref={inputRef}
                  placeholder="搜索应用名称、路径或快捷命令…"
                  className="kw-cmd-input min-h-11 w-full bg-transparent text-base text-[var(--color-text-primary)] placeholder:text-[var(--color-text-muted)] focus:outline-none md:min-h-8 md:text-sm"
                />
                <button
                  type="button"
                  onClick={() => setCmdOpen(false)}
                  aria-label="按 Esc 关闭命令面板"
                  className="inline-flex h-7 shrink-0 cursor-pointer items-center rounded-[var(--radius-xs)] border border-[var(--color-border-subtle)] bg-[var(--color-bg-subtle)] px-2 font-mono text-xs leading-none text-[var(--color-text-muted)] transition-colors hover:border-[var(--color-border-strong)] hover:text-[var(--color-text-primary)]"
                >
                  Esc
                </button>
              </div>

              <Command.List className="flex-1 overflow-y-auto overscroll-contain p-1.5">
                <Command.Empty className="py-10 text-center kw-text-meta text-[var(--color-text-muted)]">
                  没有匹配的服务或命令
                </Command.Empty>

                {services.length > 0 && (
                  <Command.Group heading="应用入口">
                    {services.map((svc) => {
                      const mode = serviceAccessMode(svc);
                      const meta = accessModeMeta(mode);
                      return (
                        <Command.Item
                          key={svc.id}
                          value={`${svc.name} ${svc.path} ${svc.category || ''} ${svc.host}:${svc.port} ${meta.label} ${meta.shortLabel}`}
                          onSelect={() =>
                            runAndClose(() => {
                              openApp(svc);
                            })
                          }
                          className="flex cursor-pointer items-center justify-between gap-3 rounded-[var(--radius-sm)] px-2.5 py-2 text-sm text-[var(--color-text-primary)] aria-selected:bg-[var(--color-bg-subtle)]"
                        >
                          <span className="flex min-w-0 items-center gap-2.5">
                            <ServiceAvatar svc={svc} size="xs" />
                            <span className="truncate font-medium">{svc.name}</span>
                          </span>
                          <span className="flex shrink-0 items-center gap-2">
                            <AccessModeBadge mode={mode} size="xs" />
                            <span className="hidden font-mono text-xs text-[var(--color-text-muted)] sm:inline">
                              /p{svc.path}/
                            </span>
                          </span>
                        </Command.Item>
                      );
                    })}
                  </Command.Group>
                )}

                <Command.Group heading="快捷操作" className="mt-1">
                  <CmdAction
                    icon={<Plus className="h-4 w-4" />}
                    label="添加应用"
                    hint="接入内网或本机服务"
                    onSelect={() => runAndClose(() => openEditor(null))}
                  />
                  <CmdAction
                    icon={<Share2 className="h-4 w-4" />}
                    label="新建对外分享"
                    hint="分享应用、任意内网链接或本地文件"
                    onSelect={() => runAndClose(() => openNewShare())}
                  />
                  <CmdAction
                    icon={<Share2 className="h-4 w-4" />}
                    label="前往分享中心"
                    hint="管理全部 /s/<key>/ 代理分享"
                    onSelect={() => runAndClose(() => setTab('shares'))}
                  />
                  <CmdAction
                    icon={<RefreshCw className="h-4 w-4" />}
                    label="探测服务状态"
                    hint="刷新全部健康检查"
                    onSelect={() => runAndClose(() => void probeHealth())}
                  />
                  <CmdAction
                    icon={<Smartphone className="h-4 w-4" />}
                    label="装到手机桌面"
                    hint="独立 PWA 引导"
                    onSelect={() => runAndClose(() => setInstallOpen(true))}
                  />
                  <CmdAction
                    icon={<Activity className="h-4 w-4" />}
                    label="前往动态"
                    hint="实时运行状态与健康脉搏"
                    onSelect={() => runAndClose(() => setTab('pulse'))}
                  />
                  <CmdAction
                    icon={<ScrollText className="h-4 w-4" />}
                    label="前往安全与操作日志"
                    hint="登录审计与运维记录"
                    onSelect={() => runAndClose(() => setTab('logs'))}
                  />
                  <CmdAction
                    icon={<UserRound className="h-4 w-4" />}
                    label="前往我的"
                    hint="推送、Passkey 与网关设置"
                    onSelect={() => runAndClose(() => setTab('me'))}
                  />
                </Command.Group>
              </Command.List>
            </Command>
          </motion.div>
        </div>
      )}
    </AnimatePresence>,
    document.body
  );
}

function CmdAction({
  icon,
  label,
  hint,
  onSelect
}: {
  icon: React.ReactNode;
  label: string;
  hint: string;
  onSelect: () => void;
}) {
  return (
    <Command.Item
      value={`${label} ${hint}`}
      onSelect={onSelect}
      className="flex cursor-pointer items-center justify-between gap-3 rounded-[var(--radius-sm)] px-2.5 py-2 text-sm text-[var(--color-text-primary)] aria-selected:bg-[var(--color-bg-subtle)]"
    >
      <span className="flex items-center gap-2.5 font-medium">
        <span className="flex h-6 w-6 shrink-0 items-center justify-center rounded-[var(--radius-xs)] bg-[var(--color-bg-subtle)] text-[var(--color-text-secondary)]">
          {icon}
        </span>
        <span>{label}</span>
      </span>
      <span className="text-xs text-[var(--color-text-muted)]">{hint}</span>
    </Command.Item>
  );
}

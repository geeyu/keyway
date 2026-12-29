import { useEffect, useRef } from 'react';
import { Command } from 'cmdk';
import {
  Activity,
  Globe,
  Lock,
  Plus,
  RefreshCw,
  ScrollText,
  Search,
  Share2,
  Shield,
  Smartphone,
  UserRound,
  Wifi
} from 'lucide-react';
import { AnimatePresence, motion } from 'motion/react';
import { serviceAccessMode } from '../lib/api';
import { accessModeMeta } from '../lib/icons';
import { useKeyway } from '../lib/store';
import type { AccessMode } from '../lib/types';
import { acquireDesktopScrollLock } from './GlassSheet';
import { ServiceAvatar } from './ServiceAvatar';

const PERM_GLYPH: Record<AccessMode, typeof Lock> = {
  private: Lock,
  lan: Wifi,
  lan_only: Shield,
  public: Globe
};

export function CommandPalette() {
  const {
    cmdOpen,
    setCmdOpen,
    services,
    setTab,
    openApp,
    openEditor,
    openNewShare,
    probeHealth,
    setInstallOpen
  } = useKeyway();

  const inputRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    if (!cmdOpen) return;
    const releaseScrollLock = acquireDesktopScrollLock();
    const id = window.requestAnimationFrame(() => inputRef.current?.focus());
    return () => {
      window.cancelAnimationFrame(id);
      releaseScrollLock();
    };
  }, [cmdOpen]);

  const runAndClose = (fn: () => void) => {
    setCmdOpen(false);
    setTimeout(fn, 60);
  };

  return (
    <AnimatePresence>
      {cmdOpen && (
        <div className="fixed inset-0 z-50 flex items-start justify-center px-4 pt-24">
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
            initial={{ opacity: 0, scale: 0.98, y: -6 }}
            animate={{ opacity: 1, scale: 1, y: 0 }}
            exit={{ opacity: 0, scale: 0.98, y: -4 }}
            transition={{ duration: 0.15, ease: [0.2, 0, 0, 1] }}
            className="kw-overlay relative z-10 w-full max-w-[var(--kw-modal-w-lg)] overflow-hidden rounded-[var(--radius-lg)]"
          >
            <Command label="快速跳转与命令面板" className="flex flex-col" style={{ maxHeight: '68dvh' }}>
              <div className="flex items-center gap-2.5 border-b border-[var(--color-border-subtle)] px-3.5 py-2.5">
                <Search className="h-4 w-4 shrink-0 text-[var(--color-text-muted)]" />
                <Command.Input
                  ref={inputRef}
                  placeholder="搜索应用名称、路径或快捷命令…"
                  className="kw-cmd-input w-full bg-transparent text-base text-[var(--color-text-primary)] placeholder:text-[var(--color-text-muted)] md:text-sm"
                />
                <kbd className="rounded-[var(--radius-xs)] border border-[var(--color-border-subtle)] bg-[var(--color-bg-subtle)] px-1.5 py-0.5 font-mono text-xs leading-none text-[var(--color-text-muted)]">
                  Esc
                </kbd>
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
                      const PermIcon = PERM_GLYPH[mode];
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
                            <span
                              className={`inline-flex h-5 items-center gap-1 rounded-full px-2 text-xs font-semibold leading-none ${meta.toneClass}`}
                            >
                              <PermIcon className="h-2.5 w-2.5 shrink-0" strokeWidth={2.25} />
                              <span>{meta.shortLabel}</span>
                            </span>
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
    </AnimatePresence>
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

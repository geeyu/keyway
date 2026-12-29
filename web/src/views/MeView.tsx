import { lazy, Suspense, useEffect, useState, type ReactNode } from 'react';
import {
  ArrowUpCircle,
  Bell,
  CheckCircle2,
  ChevronRight,
  Copy,
  Database,
  ExternalLink,
  Fingerprint,
  Globe,
  KeyRound,
  Laptop,
  Lock,
  LogOut,
  RefreshCw,
  Share2,
  ShieldCheck,
  Smartphone,
  Terminal
} from 'lucide-react';
import { KeywayMark } from '../components/layout/KeywayMark';
import { GlassIconTile } from '../components/service/ServiceAvatar';
import { Preloader } from '../components/ui/Spinner';
import { api, boot, copyText } from '../lib/api';
import { triggerHaptic } from '../lib/haptics';
import type { GlassTone } from '../lib/icons';
import { useGatewayData, useNavigation, useOverlayActions } from '../lib/store';
import type { SettingsSection } from '../sheets/SettingsEditSheet';

const BackupSheet = lazy(() => import('../sheets/BackupSheet').then((m) => ({ default: m.BackupSheet })));
const CLISheet = lazy(() => import('../sheets/CLISheet').then((m) => ({ default: m.CLISheet })));
const PasskeysSheet = lazy(() => import('../sheets/PasskeysSheet').then((m) => ({ default: m.PasskeysSheet })));
const PasswordSheet = lazy(() => import('../sheets/PasswordSheet').then((m) => ({ default: m.PasswordSheet })));
const SessionsSheet = lazy(() => import('../sheets/SessionsSheet').then((m) => ({ default: m.SessionsSheet })));
const SettingsEditSheet = lazy(() =>
  import('../sheets/SettingsEditSheet').then((m) => ({ default: m.SettingsEditSheet }))
);
const TokensSheet = lazy(() => import('../sheets/TokensSheet').then((m) => ({ default: m.TokensSheet })));

function LazySheet({ active, children }: { active: boolean; children: ReactNode }) {
  const [mounted, setMounted] = useState(active);
  useEffect(() => {
    if (active && !mounted) setMounted(true);
  }, [active, mounted]);
  if (!mounted) return null;
  return <Suspense fallback={null}>{children}</Suspense>;
}

interface UpdateCheckResponse {
  current?: string;
  latest?: string;
  has_update?: boolean;
  release_url?: string;
  error?: string;
}

export function MeView({ onOpenPush }: { onOpenPush: () => void }) {
  const { settings, pushSubscribed, activeSharesCount } = useGatewayData();
  const { openSharesManager } = useNavigation();
  const { setInstallOpen } = useOverlayActions();

  const [passkeysOpen, setPasskeysOpen] = useState(false);
  const [tokensOpen, setTokensOpen] = useState(false);
  const [sessionsOpen, setSessionsOpen] = useState(false);
  const [passwordOpen, setPasswordOpen] = useState(false);
  const [settingsSec, setSettingsSec] = useState<SettingsSection>(null);
  const [backupOpen, setBackupOpen] = useState(false);
  const [cliOpen, setCLIOpen] = useState(false);

  const [checkingUpdate, setCheckingUpdate] = useState(false);
  const [updateResult, setUpdateResult] = useState<UpdateCheckResponse | null>(null);
  const [updateError, setUpdateError] = useState('');

  const siteTitle = settings.site_title || boot.site_title || 'Keyway';

  const handleCheckUpdate = async () => {
    if (checkingUpdate) return;
    triggerHaptic('light');
    setCheckingUpdate(true);
    setUpdateError('');
    try {
      const res = await api<UpdateCheckResponse>('/_/api/system/update-check');
      if (res?.error) {
        setUpdateResult(null);
        setUpdateError(res.error);
      } else {
        setUpdateResult(res || {});
      }
    } catch (err) {
      setUpdateResult(null);
      setUpdateError(err instanceof Error ? err.message : '无法连接更新服务，请稍后重试');
    } finally {
      setCheckingUpdate(false);
    }
  };

  const hasUpdate = Boolean(updateResult?.has_update);
  const latestVersion = (updateResult?.latest || '').trim();
  const safeReleaseUrl =
    updateResult?.release_url && /^https?:\/\//i.test(updateResult.release_url.trim())
      ? updateResult.release_url.trim()
      : '';

  return (
    <div className="mx-auto w-full max-w-[var(--size-container-max)] space-y-6">
      {/* Desktop Unified Hero Header Card (strictly aligned with Apps / Pulse / Logs left & right anchors) */}
      <section className="kw-surface hidden flex-wrap items-center justify-between gap-4 rounded-[var(--radius-lg)] px-5 py-4 lg:flex">
        <div className="flex min-w-0 items-center gap-3.5">
          <KeywayMark className="h-11 w-11" />
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <h1 className="text-xl font-semibold tracking-tight text-[var(--color-text-primary)]">
                我的
              </h1>
              <span className="font-mono text-sm font-semibold text-[var(--color-text-secondary)]">
                {boot.username || 'owner'}
              </span>
              <span className="inline-flex items-center gap-1 rounded-full border border-emerald-700/25 bg-[var(--color-accent-ok-soft)] px-2.5 py-0.5 text-xs font-semibold text-[var(--color-accent-ok)]">
                <ShieldCheck className="h-3 w-3" />
                <span>2FA 已保护</span>
              </span>
              <span className="rounded-[var(--radius-xs)] border border-[var(--color-border-subtle)] bg-[var(--color-bg-subtle)] px-1.5 py-0.5 font-mono text-xs text-[var(--color-text-secondary)]">
                {boot.version.split('-')[0]}
              </span>
            </div>
            <p className="mt-1 truncate kw-text-meta text-[var(--color-text-secondary)]">
              <span>{siteTitle}</span>
              <span className="mx-1.5 text-[var(--color-border-strong)]">/</span>
              <span className="font-mono">监听 :{boot.port}</span>
            </p>
          </div>
        </div>

        <div className="flex shrink-0 items-center gap-2">
          <form method="POST" action="/_/auth/logout">
            <button type="submit" className="kw-btn-danger h-9 rounded-full px-4 text-sm">
              <LogOut className="h-3.5 w-3.5" />
              <span>退出登录</span>
            </button>
          </form>
        </div>
      </section>

      {/* Mobile Account Hero Card */}
      <div className="kw-surface rounded-[var(--radius-lg)] p-4 lg:hidden">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex min-w-0 items-center gap-3.5">
            <KeywayMark className="h-12 w-12" />
            <div className="min-w-0">
              <div className="flex items-center gap-2">
                <span className="truncate text-base font-semibold tracking-tight text-[var(--color-text-primary)]">
                  {boot.username || 'owner'}
                </span>
                <span className="rounded-[var(--radius-xs)] border border-[var(--color-border-subtle)] bg-[var(--color-bg-subtle)] px-1.5 py-0.5 font-mono text-xs text-[var(--color-text-secondary)]">
                  {boot.version.split('-')[0]}
                </span>
              </div>
              <div className="mt-0.5 truncate kw-text-meta text-[var(--color-text-muted)]">
                {siteTitle} · :{boot.port}
              </div>
            </div>
          </div>

          <button
            type="button"
            onClick={() => setInstallOpen(true)}
            className="kw-btn-sec h-11 w-full rounded-full px-4 text-sm"
          >
            <Smartphone className="h-4 w-4" />
            <span>装到手机桌面</span>
          </button>
        </div>
      </div>

      {/* Desktop 2-Column Balanced Settings Grid (all settings fit cleanly above fold on 1440x900) */}
      <div className="grid grid-cols-1 gap-6 lg:grid-cols-2 lg:items-start">
        {/* Group 1: Security & Notifications */}
        <section className="space-y-2.5">
          <h2 className="px-0.5 kw-text-meta font-semibold text-[var(--color-text-secondary)]">
            通知与安全
          </h2>
          <div className="kw-ios-group overflow-hidden rounded-[var(--radius-lg)]">
            <SettingsRow
              icon={Bell}
              tone="sapphire"
              title="系统推送通知"
              value={pushSubscribed ? '本机已开启' : '未开启'}
              valueTone={pushSubscribed ? 'ok' : undefined}
              onClick={onOpenPush}
            />
            <SettingsRow
              icon={Fingerprint}
              tone="violet"
              title="Passkey 生物识别"
              value="免密登录"
              onClick={() => setPasskeysOpen(true)}
            />
            <SettingsRow
              icon={Share2}
              tone="teal"
              title="对外分享中心"
              value={activeSharesCount > 0 ? `${activeSharesCount} 条生效` : '管理与创建'}
              onClick={() => openSharesManager()}
            />
            <SettingsRow
              icon={Laptop}
              tone="indigo"
              title="活跃设备会话"
              onClick={() => setSessionsOpen(true)}
            />
            <SettingsRow
              icon={Lock}
              tone="amber"
              title="修改登录密码"
              onClick={() => setPasswordOpen(true)}
            />
            <SettingsRow
              icon={ShieldCheck}
              tone="emerald"
              title="两步验证（TOTP）"
              value="已启用"
              valueTone="ok"
              href="/_/auth/2fa/setup"
            />
          </div>
        </section>

        {/* Group 2: Gateway & Tools */}
        <section className="space-y-2.5">
          <h2 className="px-0.5 kw-text-meta font-semibold text-[var(--color-text-secondary)]">
            网关与工具
          </h2>
          <div className="kw-ios-group overflow-hidden rounded-[var(--radius-lg)]">
            <SettingsRow
              icon={Globe}
              tone="sapphire"
              title="网关与域名设置"
              value={(settings.public_origin || '自动').replace(/^https?:\/\//, '')}
              monoValue
              onClick={() => setSettingsSec('gateway')}
            />
            <SettingsRow
              icon={KeyRound}
              tone="amber"
              title="访问令牌"
              value="CLI / Webhook"
              onClick={() => setTokensOpen(true)}
            />
            <SettingsRow
              icon={Database}
              tone="indigo"
              title="数据热备份"
              onClick={() => setBackupOpen(true)}
            />
            <SettingsRow
              icon={Terminal}
              tone="obsidian"
              title="CLI 速查"
              onClick={() => setCLIOpen(true)}
            />
            <div>
              <button
                type="button"
                onClick={() => void handleCheckUpdate()}
                disabled={checkingUpdate}
                className="flex min-h-14 w-full cursor-pointer items-center justify-between gap-3 px-4 py-2.5 text-left transition-colors hover:bg-[var(--color-bg-canvas)] disabled:cursor-wait"
              >
                <span className="flex min-w-0 items-center gap-3">
                  <GlassIconTile
                    icon={hasUpdate ? ArrowUpCircle : RefreshCw}
                    tone={hasUpdate ? 'sapphire' : 'emerald'}
                    variant="frosted"
                    size="sm"
                    className="h-8 w-8"
                  />
                  <span className="min-w-0">
                    <span className="block truncate text-sm font-medium text-[var(--color-text-primary)]">
                      检查更新
                    </span>
                    <span className="block truncate font-mono text-xs text-[var(--color-text-muted)] tabular">
                      当前 {boot.version}
                    </span>
                  </span>
                </span>
                <span className="flex shrink-0 items-center gap-1.5">
                  {checkingUpdate ? (
                    <span className="inline-flex items-center gap-1.5 kw-text-meta text-[var(--color-text-muted)]">
                      <Preloader className="h-3.5 w-3.5" />
                      <span>检查中…</span>
                    </span>
                  ) : hasUpdate ? (
                    <span className="inline-flex items-center gap-1 rounded-full bg-[var(--color-accent-primary-soft)] px-2.5 py-0.5 text-xs font-semibold text-[var(--color-accent-primary)]">
                      <span>发现新版本</span>
                    </span>
                  ) : updateResult && !updateError ? (
                    <span className="inline-flex items-center gap-1 rounded-full bg-[var(--color-accent-ok-soft)] px-2.5 py-0.5 text-xs font-semibold text-[var(--color-accent-ok)]">
                      <CheckCircle2 className="h-3.5 w-3.5 shrink-0" />
                      <span>已是最新</span>
                    </span>
                  ) : (
                    <>
                      <span className="kw-text-meta text-[var(--color-text-muted)]">
                        点击检查
                      </span>
                      <ChevronRight className="h-4 w-4 text-[var(--color-text-muted)] opacity-70" strokeWidth={1.8} />
                    </>
                  )}
                </span>
              </button>

              {hasUpdate && !checkingUpdate && (
                <div className="px-4 pb-3.5">
                  <div className="space-y-2.5 rounded-[var(--radius-sm)] border border-blue-200/80 bg-[var(--color-accent-primary-soft)] p-3">
                    <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
                      <span className="font-semibold text-[var(--color-accent-primary)]">
                        发现新版本 {latestVersion}
                      </span>
                      <span className="font-mono text-[var(--color-text-secondary)] tabular">
                        {boot.version} → {latestVersion}
                      </span>
                    </div>
                    <div className="flex flex-wrap items-center gap-2">
                      <button
                        type="button"
                        onClick={() => {
                          triggerHaptic('light');
                          void copyText('keyway upgrade', '已复制升级命令');
                        }}
                        className="kw-btn-primary h-8 rounded-full px-3 text-xs"
                      >
                        <Copy className="h-3.5 w-3.5" />
                        <span>复制升级命令</span>
                      </button>
                      {safeReleaseUrl && (
                        <a
                          href={safeReleaseUrl}
                          target="_blank"
                          rel="noopener noreferrer"
                          className="kw-btn-sec h-8 rounded-full px-3 text-xs"
                        >
                          <ExternalLink className="h-3.5 w-3.5" />
                          <span>查看发布说明</span>
                        </a>
                      )}
                    </div>
                  </div>
                </div>
              )}

              {updateResult && !hasUpdate && !updateError && !checkingUpdate && (
                <div className="px-4 pb-3.5">
                  <div className="flex items-center gap-2 rounded-[var(--radius-sm)] border border-emerald-700/20 bg-[var(--color-accent-ok-soft)] px-3 py-2 text-xs font-medium text-[var(--color-accent-ok)] tabular">
                    <CheckCircle2 className="h-3.5 w-3.5 shrink-0" />
                    <span>已是最新版本 ({latestVersion || boot.version})</span>
                  </div>
                </div>
              )}

              {updateError && !checkingUpdate && (
                <div className="px-4 pb-3.5">
                  <div className="rounded-[var(--radius-sm)] border border-[var(--color-border-subtle)] bg-[var(--color-bg-subtle)] px-3 py-2 text-xs leading-relaxed text-[var(--color-text-secondary)]">
                    更新检查未完成：{updateError}
                  </div>
                </div>
              )}
            </div>
          </div>
        </section>
      </div>

      {/* Mobile Sign Out */}
      <form method="POST" action="/_/auth/logout" className="lg:hidden">
        <button
          type="submit"
          className="kw-btn-danger h-11 w-full rounded-full text-sm"
        >
          <LogOut className="h-4 w-4" />
          <span>退出当前账号</span>
        </button>
      </form>

      {/* On-demand Lazy Sheets */}
      <LazySheet active={passkeysOpen}>
        <PasskeysSheet open={passkeysOpen} onOpenChange={setPasskeysOpen} />
      </LazySheet>
      <LazySheet active={tokensOpen}>
        <TokensSheet open={tokensOpen} onOpenChange={setTokensOpen} />
      </LazySheet>
      <LazySheet active={sessionsOpen}>
        <SessionsSheet open={sessionsOpen} onOpenChange={setSessionsOpen} />
      </LazySheet>
      <LazySheet active={passwordOpen}>
        <PasswordSheet open={passwordOpen} onOpenChange={setPasswordOpen} />
      </LazySheet>
      <LazySheet active={Boolean(settingsSec)}>
        <SettingsEditSheet section={settingsSec} onClose={() => setSettingsSec(null)} />
      </LazySheet>
      <LazySheet active={backupOpen}>
        <BackupSheet open={backupOpen} onOpenChange={setBackupOpen} />
      </LazySheet>
      <LazySheet active={cliOpen}>
        <CLISheet open={cliOpen} onOpenChange={setCLIOpen} />
      </LazySheet>
    </div>
  );
}

function SettingsRow({
  icon,
  tone = 'slate',
  title,
  value,
  valueTone,
  monoValue,
  onClick,
  href
}: {
  icon: typeof Bell;
  tone?: GlassTone;
  title: string;
  value?: string;
  valueTone?: 'ok';
  monoValue?: boolean;
  onClick?: () => void;
  href?: string;
}) {
  const inner = (
    <>
      <span className="flex min-w-0 items-center gap-3">
        <GlassIconTile icon={icon} tone={tone} variant="frosted" size="sm" className="h-8 w-8" />
        <span className="truncate text-sm font-medium text-[var(--color-text-primary)]">{title}</span>
      </span>
      <span className="flex shrink-0 items-center gap-1.5">
        {value && (
          <span
            className={`max-w-44 truncate kw-text-meta ${
              monoValue ? 'font-mono' : ''
            } ${valueTone === 'ok' ? 'font-medium text-[var(--color-accent-ok)]' : 'text-[var(--color-text-muted)]'}`}
          >
            {value}
          </span>
        )}
        <ChevronRight className="h-4 w-4 text-[var(--color-text-muted)] opacity-70" strokeWidth={1.8} />
      </span>
    </>
  );

  const cls =
    'flex min-h-14 w-full cursor-pointer items-center justify-between gap-3 px-4 py-2.5 text-left transition-colors hover:bg-[var(--color-bg-canvas)]';

  if (href) {
    return (
      <a href={href} className={cls}>
        {inner}
      </a>
    );
  }
  return (
    <button type="button" onClick={onClick} className={cls}>
      {inner}
    </button>
  );
}

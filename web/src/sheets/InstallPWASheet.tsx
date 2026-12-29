import { useEffect, useMemo, useState } from 'react';
import { AlertTriangle, Copy, QrCode, ShieldCheck } from 'lucide-react';
import { GlassSheet } from '../components/ui/GlassSheet';
import { KeywayMark } from '../components/layout/KeywayMark';
import { SpringSegmented } from '../components/ui/NativePrimitives';
import { boot, copyText, lanOrigin } from '../lib/api';
import { triggerHaptic } from '../lib/haptics';
import { useGatewayData, useOverlayActions, useOverlayState } from '../lib/store';

interface EntryOption {
  value: string;
  label: string;
  url: string;
}

export function InstallPWASheet() {
  const { installOpen } = useOverlayState();
  const { setInstallOpen } = useOverlayActions();
  const { settings } = useGatewayData();
  const title = settings.site_title || boot.site_title || 'Keyway';

  const pubUrl = settings.public_origin ? `${settings.public_origin.replace(/\/+$/, '')}/` : '';
  const curUrl = typeof window !== 'undefined' ? `${window.location.origin.replace(/\/+$/, '')}/` : '';
  const rawLan = lanOrigin(settings);
  const lanUrl = rawLan ? `${rawLan.replace(/\/+$/, '')}/` : '';

  const entryOptions = useMemo<EntryOption[]>(() => {
    const list: EntryOption[] = [];
    const seen = new Set<string>();
    const add = (value: string, label: string, url: string) => {
      if (!url || seen.has(url)) return;
      seen.add(url);
      list.push({ value, label, url });
    };
    if (pubUrl) add('public', '公网入口', pubUrl);
    if (curUrl && !seen.has(curUrl)) {
      add('current', pubUrl ? (lanUrl === curUrl ? '内网 / 当前' : '当前入口') : '当前入口', curUrl);
    }
    if (lanUrl && !seen.has(lanUrl)) {
      add('lan', '内网入口', lanUrl);
    }
    return list;
  }, [pubUrl, curUrl, lanUrl]);

  const [selectedKey, setSelectedKey] = useState<string>(() => entryOptions[0]?.value || 'public');
  const [qrFailed, setQrFailed] = useState(false);

  useEffect(() => {
    if (installOpen) {
      setSelectedKey(entryOptions[0]?.value || 'public');
      setQrFailed(false);
    }
  }, [installOpen, entryOptions]);

  const activeOption = entryOptions.find((o) => o.value === selectedKey) || entryOptions[0];
  const activeUrl = activeOption?.url || pubUrl || curUrl;
  const isHttps = activeUrl.startsWith('https://');

  useEffect(() => {
    setQrFailed(false);
  }, [activeUrl]);

  return (
    <GlassSheet
      open={installOpen}
      onOpenChange={setInstallOpen}
      title="安装到手机桌面"
      subtitle={`${title} · 全屏运行，支持系统推送与桌面图标直达`}
      lead={<KeywayMark className="h-9 w-9 shrink-0 rounded-[var(--radius-sm)]" />}
      maxWidthClass="max-w-[var(--kw-modal-w-md)]"
    >
      <div className="space-y-4">
        {/* Scannable Mobile QR Entry Card */}
        <div className="rounded-[var(--radius-md)] border border-[var(--t-border-subtle)] bg-[var(--t-bg-canvas)] p-4">
          {entryOptions.length > 1 && (
            <div className="mb-3.5 flex justify-center">
              <SpringSegmented
                options={entryOptions.map((o) => ({ value: o.value, label: o.label }))}
                value={activeOption?.value || ''}
                onChange={setSelectedKey}
                ariaLabel="选择手机扫码入口"
                className="w-full sm:w-auto"
              />
            </div>
          )}

          <div className="flex flex-col items-center gap-3">
            {activeUrl && !qrFailed ? (
              <img
                src={`/_/api/system/qr?url=${encodeURIComponent(activeUrl)}`}
                alt="手机扫码打开"
                width={160}
                height={160}
                onError={() => setQrFailed(true)}
                className="h-40 w-40 rounded-[var(--radius-sm)] border border-[var(--t-border-subtle)] bg-white p-2 shadow-xs"
              />
            ) : (
              <div className="flex h-40 w-40 flex-col items-center justify-center gap-1.5 rounded-[var(--radius-sm)] border border-[var(--t-border-subtle)] bg-[var(--t-bg-subtle)] px-3 text-center text-xs text-[var(--t-text-muted)]">
                <QrCode className="h-6 w-6 opacity-60" />
                <span>二维码暂不可用，请复制下方链接打开</span>
              </div>
            )}

            <div className="flex w-full items-center gap-2 rounded-[var(--radius-sm)] border border-[var(--t-border-subtle)] bg-[var(--color-bg-surface)] px-3 py-2">
              <span className="min-w-0 flex-1 truncate font-mono text-xs text-[var(--t-text-secondary)] tabular">
                {activeUrl}
              </span>
              <button
                type="button"
                onClick={() => {
                  triggerHaptic('light');
                  void copyText(activeUrl, '已复制手机访问地址');
                }}
                className="kw-btn-sec h-8 shrink-0 rounded-full px-3 text-xs"
              >
                <Copy className="h-3.5 w-3.5" />
                <span>复制</span>
              </button>
            </div>
          </div>
        </div>

        {/* HTTPS Readiness Indicator */}
        {isHttps ? (
          <div className="flex items-start gap-2.5 rounded-[var(--radius-md)] border border-emerald-700/25 bg-[var(--color-accent-ok-soft)] px-3.5 py-2.5 text-xs leading-relaxed text-[var(--color-accent-ok)]">
            <ShieldCheck className="mt-0.5 h-4 w-4 shrink-0" />
            <span className="font-medium">已启用 HTTPS · 手机端支持 FaceID 登录与原生系统推送</span>
          </div>
        ) : (
          <div className="flex items-start gap-2.5 rounded-[var(--radius-md)] border border-amber-500/25 bg-[var(--color-accent-warn-soft)] px-3.5 py-2.5 text-xs leading-relaxed text-[var(--color-accent-warn)]">
            <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" />
            <span>
              当前为 HTTP，手机可正常浏览但无法开启 FaceID / iOS 推送；无公网 IP 推荐用 Tailscale Serve（自动 HTTPS）或 Cloudflare Tunnel。
            </span>
          </div>
        )}

        {/* 3-Step Add to Home Screen Guide */}
        <div className="space-y-2.5 rounded-[var(--radius-md)] border border-[var(--t-border-subtle)] bg-[var(--t-bg-subtle)] p-4 kw-text-meta text-[var(--t-text-primary)]">
          <Step n={1} text="用 iPhone Safari 打开当前网址（或某个服务的 /_/app/<路径> 入口）" />
          <Step n={2} text="点击底部工具栏「分享 ⎋」按钮（Android 点右上角菜单），选择「添加到主屏幕」" />
          <Step n={3} text="点击右上角「添加」即可生成独立桌面图标，之后点开即为全屏客户端" />
        </div>

        <p className="text-xs leading-relaxed text-[var(--t-text-muted)]">
          提示：如需把单个内部服务（如 OpenWebUI / Jupyter）装成独立 App 图标，在「应用」页长按该卡片选「App 模式打开 / 装到手机桌面」即可。
        </p>
      </div>
    </GlassSheet>
  );
}

function Step({ n, text }: { n: number; text: string }) {
  return (
    <div className="flex items-start gap-2.5">
      <span className="mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-[var(--t-ink-bg)] text-xs font-semibold text-[var(--t-ink-fg)] tabular">
        {n}
      </span>
      <span className="leading-relaxed">{text}</span>
    </div>
  );
}

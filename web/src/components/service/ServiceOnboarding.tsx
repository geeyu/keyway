import { useEffect, useState } from 'react';
import { Globe, Plus, Radar, Smartphone, Sparkles, X } from 'lucide-react';
import { api } from '../../lib/api';
import type { ListeningPort, Service } from '../../lib/types';

export function FirstRunOnboardingCard({
  onAddService,
  onOpenInstall,
  onDismiss
}: {
  onAddService: () => void;
  onOpenInstall: () => void;
  onDismiss: () => void;
}) {
  return (
    <section
      aria-label="快速上手引导"
      className="kw-surface rounded-[var(--radius-lg)] p-5 lg:p-6"
    >
      <div className="flex items-start justify-between gap-3">
        <div className="flex min-w-0 items-center gap-2.5">
          <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-[var(--radius-sm)] bg-[var(--color-accent-primary-soft)] text-[var(--color-accent-primary)]">
            <Sparkles className="h-4 w-4" />
          </span>
          <h2 className="text-base font-semibold tracking-tight text-[var(--color-text-primary)]">
            欢迎使用 Keyway · 3 步快速上手
          </h2>
        </div>
        <button
          type="button"
          onClick={onDismiss}
          aria-label="收起新手引导"
          title="不再显示"
          className="kw-btn-ghost h-8 w-8 shrink-0 rounded-full text-[var(--color-text-muted)]"
        >
          <X className="h-4 w-4" />
        </button>
      </div>

      <div className="mt-4 grid grid-cols-1 gap-3 lg:grid-cols-3">
        {/* Step 1 */}
        <div className="flex flex-col justify-between gap-3.5 rounded-[var(--radius-md)] border border-[var(--color-border-subtle)] bg-[var(--color-bg-canvas)]/75 p-4">
          <div>
            <div className="flex items-center gap-2">
              <span className="flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-[var(--color-accent-primary)] text-xs font-semibold text-[var(--color-text-on-accent)] tabular">
                1
              </span>
              <h3 className="text-sm font-semibold text-[var(--color-text-primary)]">
                挂载第一个服务
              </h3>
            </div>
            <p className="mt-1.5 text-xs leading-relaxed text-[var(--color-text-secondary)]">
              自动扫描本机监听端口或手动填写内网地址，即刻纳入统一网关保护。
            </p>
          </div>
          <button
            type="button"
            onClick={onAddService}
            className="kw-btn-primary h-9 w-full rounded-full px-3.5 text-xs sm:w-auto sm:self-start"
          >
            <Plus className="h-3.5 w-3.5" strokeWidth={2.2} />
            <span>添加应用 / 扫描本机端口</span>
          </button>
        </div>

        {/* Step 2 */}
        <div className="flex flex-col justify-between gap-3.5 rounded-[var(--radius-md)] border border-[var(--color-border-subtle)] bg-[var(--color-bg-canvas)]/75 p-4">
          <div>
            <div className="flex items-center gap-2">
              <span className="flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-[var(--color-bg-subtle)] text-xs font-semibold text-[var(--color-text-primary)] tabular">
                2
              </span>
              <h3 className="text-sm font-semibold text-[var(--color-text-primary)]">
                配置远程访问（无公网也能用）
              </h3>
            </div>
            <p className="mt-1.5 text-xs leading-relaxed text-[var(--color-text-secondary)]">
              内网直连 / Tailscale Serve 自动 HTTPS / 节点小宝 / Cloudflare Tunnel
            </p>
          </div>
          <div className="inline-flex items-center gap-1.5 text-xs text-[var(--color-text-muted)]">
            <Globe className="h-3.5 w-3.5 shrink-0 text-[var(--color-accent-primary)]" />
            <span>可在「我的 → 网关与域名设置」中随时调整</span>
          </div>
        </div>

        {/* Step 3 */}
        <div className="flex flex-col justify-between gap-3.5 rounded-[var(--radius-md)] border border-[var(--color-border-subtle)] bg-[var(--color-bg-canvas)]/75 p-4">
          <div>
            <div className="flex items-center gap-2">
              <span className="flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-[var(--color-bg-subtle)] text-xs font-semibold text-[var(--color-text-primary)] tabular">
                3
              </span>
              <h3 className="text-sm font-semibold text-[var(--color-text-primary)]">
                装到手机桌面
              </h3>
            </div>
            <p className="mt-1.5 text-xs leading-relaxed text-[var(--color-text-secondary)]">
              手机扫码即可打开，添加到主屏幕后支持全屏运行与系统推送通知。
            </p>
          </div>
          <button
            type="button"
            onClick={onOpenInstall}
            className="kw-btn-sec h-9 w-full rounded-full px-3.5 text-xs sm:w-auto sm:self-start"
          >
            <Smartphone className="h-3.5 w-3.5" />
            <span>扫码装到手机</span>
          </button>
        </div>
      </div>
    </section>
  );
}

export function EmptyHero({ onOpenEditor }: { onOpenEditor: (preset?: Partial<Service>) => void }) {
  const [ports, setPorts] = useState<ListeningPort[]>([]);

  useEffect(() => {
    api<{ ports?: ListeningPort[] }>('/_/api/system/ports')
      .then((res) => setPorts((res.ports || []).filter((p) => !p.registered).slice(0, 6)))
      .catch(() => setPorts([]));
  }, []);

  return (
    <div className="kw-surface rounded-[var(--radius-lg)] p-6">
      <div className="max-w-xl">
        <h2 className="text-base font-semibold tracking-tight text-[var(--color-text-primary)]">
          接入你的第一个本地或内网服务
        </h2>
        <p className="mt-1.5 text-sm leading-relaxed text-[var(--color-text-secondary)]">
          输入端口号或粘贴内网地址即可经由网关安全访问，支持统一身份鉴权、临时访客分享与系统推送。
        </p>

        {ports.length > 0 && (
          <div className="mt-4 space-y-2">
            <div className="flex items-center gap-1.5 text-xs font-medium text-[var(--color-text-muted)]">
              <Radar className="h-3.5 w-3.5 text-[var(--color-accent-primary)]" />
              <span>检测到运行中的端口，点击直接带入</span>
            </div>
            <div
              className={`no-scrollbar flex flex-nowrap gap-2 overflow-x-auto py-0.5 ${
                ports.length > 3 ? 'kw-scroll-mask-x pr-6' : ''
              }`}
            >
              {ports.map((p) => (
                <button
                  key={`${p.host}:${p.port}`}
                  type="button"
                  onClick={() =>
                    onOpenEditor({
                      name: p.suggested_name || p.process || `服务 ${p.port}`,
                      host: p.host && p.host !== '0.0.0.0' && p.host !== '::' ? p.host : '127.0.0.1',
                      port: p.port,
                      websocket: true,
                      access_mode: 'private'
                    })
                  }
                  className="kw-btn-sec h-9 shrink-0 rounded-full px-3.5 kw-text-meta"
                >
                  <span className="h-1.5 w-1.5 rounded-full bg-emerald-600" />
                  <span className="font-mono font-semibold">:{p.port}</span>
                  {(p.suggested_name || p.process) && (
                    <span className="text-[var(--color-text-secondary)]">
                      {(p.suggested_name || p.process || '')
                        .replace(/\uFFFD/g, '')
                        .replace(/\s*\(\d+\)\s*$/, '')
                        .trim()}
                    </span>
                  )}
                </button>
              ))}
            </div>
          </div>
        )}

        <button
          type="button"
          onClick={() => onOpenEditor({ host: '127.0.0.1', websocket: true, access_mode: 'private' })}
          className="kw-btn-primary mt-5 h-10 rounded-full px-5 text-sm"
        >
          <Plus className="h-4 w-4" strokeWidth={2.2} />
          <span>添加第一个应用</span>
        </button>
      </div>
    </div>
  );
}

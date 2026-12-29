import { useCallback, useEffect, useState } from 'react';
import { Bell, Copy, Laptop, Send, Smartphone, Terminal, Trash2 } from 'lucide-react';
import { toast } from 'sonner';
import { GlassSheet } from '../components/GlassSheet';
import { Switch } from '../components/Switch';
import {
  api,
  copyText,
  fmtTime,
  isIOSDevice,
  isStandalonePWA,
  publicOrigin,
  urlBase64ToUint8Array
} from '../lib/api';
import { useKeyway } from '../lib/store';
import type { PushSubscriptionItem } from '../lib/types';

export function PushSheet({ open, onOpenChange }: { open: boolean; onOpenChange: (v: boolean) => void }) {
  const { settings, updateSettingsLocal, setPushSubscribed, confirm } = useKeyway();
  const [loading, setLoading] = useState(false);
  const [vapidKey, setVapidKey] = useState('');
  const [subs, setSubs] = useState<PushSubscriptionItem[]>([]);
  const [healthAlerts, setHealthAlerts] = useState(true);
  const [loginAlerts, setLoginAlerts] = useState(true);
  const [curEndpoint, setCurEndpoint] = useState('');
  const [busy, setBusy] = useState(false);
  const [showAPI, setShowAPI] = useState(false);

  const loadConfig = useCallback(async () => {
    setLoading(true);
    try {
      let curSub: PushSubscription | null = null;
      if ('serviceWorker' in navigator && 'PushManager' in window) {
        const reg = await navigator.serviceWorker.getRegistration('/');
        curSub = reg?.pushManager ? await reg.pushManager.getSubscription() : null;
      }
      const cfg = await api<{
        vapid_public_key?: string;
        subscriptions?: PushSubscriptionItem[];
        health_alerts?: boolean;
        login_alerts?: boolean;
      }>('/_/api/push/config');
      const ep = curSub?.endpoint || '';
      const list = cfg.subscriptions || [];
      setVapidKey(cfg.vapid_public_key || '');
      setSubs(list);
      setHealthAlerts(cfg.health_alerts !== false);
      setLoginAlerts(cfg.login_alerts !== false);
      setCurEndpoint(ep);
      setPushSubscribed(Boolean(ep && list.some((s) => s.endpoint === ep)));
    } catch (err: any) {
      toast.error(`加载推送配置失败：${err.message}`);
    } finally {
      setLoading(false);
    }
  }, [setPushSubscribed]);

  useEffect(() => {
    if (open) void loadConfig();
  }, [open, loadConfig]);

  const currentRecord = curEndpoint ? subs.find((s) => s.endpoint === curEndpoint) : undefined;
  const iosNeedsHome = isIOSDevice() && !isStandalonePWA();
  const insecureCtx = !window.isSecureContext;
  const noPushAPI = !('serviceWorker' in navigator) || !('PushManager' in window) || typeof window.Notification === 'undefined';
  const permDenied = typeof window.Notification !== 'undefined' && Notification.permission === 'denied';
  const canSubscribe = !iosNeedsHome && !insecureCtx && !noPushAPI && !permDenied && Boolean(vapidKey);
  const pubOrigin = (settings.public_origin || '').replace(/\/+$/, '');

  const handleSubscribe = async () => {
    setBusy(true);
    try {
      const perm = await Notification.requestPermission();
      if (perm !== 'granted') {
        toast.error(perm === 'denied' ? '通知权限已被拒绝，请在系统设置中允许' : '已取消开启通知');
        return;
      }
      const reg = await navigator.serviceWorker.register('/sw.js');
      await navigator.serviceWorker.ready;
      let sub = await reg.pushManager.getSubscription();
      if (!sub) {
        sub = await reg.pushManager.subscribe({
          userVisibleOnly: true,
          applicationServerKey: urlBase64ToUint8Array(vapidKey)
        });
      }
      const raw = sub.toJSON();
      await api('/_/api/push/subscribe', {
        method: 'POST',
        body: { endpoint: raw.endpoint, keys: raw.keys || {} }
      });
      toast.success('本机系统推送已开启');
      await loadConfig();
    } catch (err: any) {
      toast.error(`开启推送失败：${err.message || err}`);
    } finally {
      setBusy(false);
    }
  };

  const handleUnsubscribe = async () => {
    if (!currentRecord) return;
    setBusy(true);
    try {
      if ('serviceWorker' in navigator && 'PushManager' in window) {
        const reg = await navigator.serviceWorker.getRegistration('/');
        const sub = reg?.pushManager ? await reg.pushManager.getSubscription() : null;
        if (sub) await sub.unsubscribe().catch(() => {});
      }
      await api(`/_/api/push/subscriptions/${encodeURIComponent(currentRecord.id)}`, { method: 'DELETE' });
      toast.success('已关闭本机系统推送');
      await loadConfig();
    } catch (err: any) {
      toast.error(err.message);
    } finally {
      setBusy(false);
    }
  };

  const handleTest = async () => {
    setBusy(true);
    try {
      const res = await api<{ result?: { sent: number; pruned: number } }>('/_/api/push/test', { method: 'POST' });
      const r = res.result || { sent: 0, pruned: 0 };
      if (r.sent > 0) toast.success(`测试推送已送达 ${r.sent} 台设备`);
      else if (r.pruned > 0) toast.error(`清理了 ${r.pruned} 个失效订阅，请重新开启`);
      else toast.error('推送服务暂未响应');
      await loadConfig();
    } catch (err: any) {
      toast.error(err.message);
    } finally {
      setBusy(false);
    }
  };

  const handleRemoveSub = async (s: PushSubscriptionItem) => {
    const ok = await confirm({
      title: `移除推送设备「${s.device_label || '已订阅设备'}」`,
      message: '移除后该设备将不再收到服务告警或 CLI 推送通知。',
      confirmLabel: '移除设备',
      danger: true
    });
    if (!ok) return;
    try {
      await api(`/_/api/push/subscriptions/${encodeURIComponent(s.id)}`, { method: 'DELETE' });
      toast.success('已移除推送设备');
      await loadConfig();
    } catch (err: any) {
      toast.error(err.message);
    }
  };

  const toggleAlert = async (field: 'push_health_alerts' | 'push_login_alerts', next: boolean) => {
    if (field === 'push_health_alerts') setHealthAlerts(next);
    else setLoginAlerts(next);
    try {
      await api('/_/api/settings', { method: 'PUT', body: { [field]: next } });
      updateSettingsLocal({ ...settings, [field]: next });
      toast.success(next ? '已开启告警推送' : '已关闭告警推送');
    } catch (err: any) {
      if (field === 'push_health_alerts') setHealthAlerts(!next);
      else setLoginAlerts(!next);
      toast.error(err.message);
    }
  };

  const cliSample = `keyway remote notify --title "构建完成" --body "点击直达服务页面" --url "/"`;
  const curlSample = `curl -X POST ${publicOrigin(settings)}/api/push/notify \\\n  -H "Authorization: Bearer <ACCESS_TOKEN>" \\\n  -H "Content-Type: application/json" \\\n  -d '{"title":"任务完成","body":"全部测试通过","url":"/"}'`;

  return (
    <GlassSheet
      open={open}
      onOpenChange={onOpenChange}
      title="系统推送通知"
      subtitle="服务掉线告警、安全登录提醒与 CLI 主动推送"
    >
      <div className="space-y-4">
        {/* Status Header */}
        <div className="flex items-center gap-3.5 rounded-[var(--radius-sm)] border border-[var(--t-border-subtle)] bg-[var(--t-bg-canvas)] p-3.5">
          <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-[var(--radius-sm)] border border-[var(--t-border-subtle)] bg-white text-[var(--color-text-primary)]">
            <Bell className="h-5 w-5" strokeWidth={1.75} />
          </span>
          <div className="min-w-0 flex-1">
            <div className="flex items-center gap-2">
              <span
                className={`inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-xs font-medium ${
                  currentRecord
                    ? 'bg-[var(--t-ok-soft)] text-[var(--t-ok)]'
                    : 'border border-[var(--t-border-subtle)] bg-white text-[var(--t-text-secondary)]'
                }`}
              >
                <span className="h-1.5 w-1.5 rounded-full bg-current" />
                {currentRecord ? '本机已订阅' : subs.length ? `其他 ${subs.length} 台设备已订阅` : '本机尚未开启'}
              </span>
            </div>
            <p className="mt-1 text-[var(--font-size-meta)] leading-relaxed text-[var(--t-text-secondary)]">
              支持 iOS 16.4+ 桌面 PWA 原生横幅、未读红点与 CLI 推送。
            </p>
          </div>
        </div>

        {iosNeedsHome && (
          <div className="rounded-[var(--radius-lg)] border border-amber-500/25 bg-amber-500/10 p-3.5 text-[var(--font-size-meta)] leading-relaxed text-amber-800 dark:text-amber-200">
            <strong>iPhone 需先「添加到主屏幕」</strong>：点击 Safari 底部「分享 ⎋ → 添加到主屏幕」，从桌面图标打开后即可一键订阅原生通知。
          </div>
        )}
        {!iosNeedsHome && insecureCtx && (
          <div className="rounded-[var(--radius-lg)] border border-amber-500/25 bg-amber-500/10 p-3.5 text-[var(--font-size-meta)] text-amber-800 dark:text-amber-200">
            当前为非安全 HTTP 连接，推送需在 HTTPS 公网域名下开启。
            {pubOrigin && (
              <a href={`${pubOrigin}/#me`} className="ml-2 font-semibold text-blue-600 underline dark:text-blue-400">
                前往 {pubOrigin}
              </a>
            )}
          </div>
        )}
        {permDenied && (
          <div className="rounded-[var(--radius-lg)] border border-red-500/25 bg-red-500/10 p-3.5 text-[var(--font-size-meta)] text-red-600 dark:text-red-400">
            通知权限已被浏览器拦截，请在系统「设置 → 通知」中允许后刷新。
          </div>
        )}

        {/* Primary Action Row */}
        <div className="flex flex-wrap gap-2">
          {currentRecord ? (
            <>
              <button
                type="button"
                disabled={busy}
                onClick={() => void handleTest()}
                className="kw-btn-primary h-9 flex-1 px-4 text-[var(--font-size-meta)]"
              >
                <Send className="h-3.5 w-3.5" />
                <span>发送测试推送</span>
              </button>
              <button
                type="button"
                disabled={busy}
                onClick={() => void handleUnsubscribe()}
                className="kw-btn-sec h-9 px-3.5 text-[var(--font-size-meta)]"
              >
                关闭本机
              </button>
            </>
          ) : (
            <>
              <button
                type="button"
                disabled={busy || !canSubscribe}
                onClick={() => void handleSubscribe()}
                className="kw-btn-primary h-9 flex-1 px-4 text-[var(--font-size-meta)]"
              >
                <Bell className="h-3.5 w-3.5" />
                <span>开启本机通知</span>
              </button>
              {subs.length > 0 && (
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => void handleTest()}
                  className="kw-btn-sec h-9 px-3.5 text-[var(--font-size-meta)]"
                >
                  <Send className="h-3.5 w-3.5" />
                  <span>向已订阅设备发测试</span>
                </button>
              )}
            </>
          )}
        </div>

        {/* Switches */}
        <div className="space-y-2">
          <div className="flex items-center justify-between gap-3 rounded-[var(--radius-md)] border border-[var(--t-border-subtle)] bg-[var(--t-bg-surface)] px-4 py-3">
            <div>
              <div className="text-sm font-medium text-[var(--t-text-primary)]">服务离线 / 恢复自动推送</div>
              <div className="text-xs text-[var(--t-text-secondary)]">后端健康状态切换时立刻发送系统横幅提醒</div>
            </div>
            <Switch checked={healthAlerts} onChange={() => void toggleAlert('push_health_alerts', !healthAlerts)} ariaLabel="服务离线与恢复自动推送" />
          </div>
          <div className="flex items-center justify-between gap-3 rounded-[var(--radius-md)] border border-[var(--t-border-subtle)] bg-[var(--t-bg-surface)] px-4 py-3">
            <div>
              <div className="text-sm font-medium text-[var(--t-text-primary)]">异常登录与限流安全告警</div>
              <div className="text-xs text-[var(--t-text-secondary)]">外部 IP 登录成功或触发限流拦截时实时通知</div>
            </div>
            <Switch checked={loginAlerts} onChange={() => void toggleAlert('push_login_alerts', !loginAlerts)} ariaLabel="异常登录与限流安全告警" />
          </div>
        </div>

        {/* Subscribed Devices */}
        {loading ? (
          <div className="py-4 text-center text-[var(--font-size-meta)] text-[var(--t-text-muted)]">正在同步订阅状态…</div>
        ) : subs.length > 0 ? (
          <div className="space-y-2">
            <div className="text-xs font-medium text-[var(--t-text-secondary)]">已订阅设备 ({subs.length})</div>
            <div className="overflow-hidden rounded-[var(--radius-md)] border border-[var(--t-border-subtle)] bg-[var(--t-bg-surface)]">
              {subs.map((s) => {
                const isMob = /iphone|ipad|android|mobile/i.test(s.user_agent || '');
                const isCur = Boolean(curEndpoint && s.endpoint === curEndpoint);
                return (
                  <div
                    key={s.id}
                    className="flex items-center justify-between gap-3 border-b border-[var(--t-border-subtle)] px-4 py-3 last:border-b-0"
                  >
                    <div className="flex min-w-0 items-center gap-3">
                      <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-[var(--radius-sm)] bg-[var(--t-bg-subtle)] text-[var(--t-text-secondary)]">
                        {isMob ? <Smartphone className="h-4 w-4" /> : <Laptop className="h-4 w-4" />}
                      </span>
                      <div className="min-w-0">
                        <div className="flex items-center gap-1.5 text-sm font-medium text-[var(--t-text-primary)]">
                          <span className="truncate">{s.device_label || '已订阅设备'}</span>
                          {isCur && (
                            <span className="rounded-[var(--radius-xs)] bg-[var(--t-accent-soft)] px-1.5 py-0.5 text-xs font-medium text-[var(--t-accent)]">
                              本机
                            </span>
                          )}
                        </div>
                        <div className="truncate font-mono text-xs text-[var(--t-text-muted)]">
                          {s.last_used_at ? `最近送达 ${fmtTime(s.last_used_at)}` : `订阅于 ${fmtTime(s.created_at)}`}
                        </div>
                      </div>
                    </div>
                    <button
                      type="button"
                      onClick={() => void handleRemoveSub(s)}
                      className="flex h-8 w-8 shrink-0 items-center justify-center rounded-[var(--radius-sm)] text-[var(--t-danger)] transition-colors hover:bg-red-500/10"
                      aria-label="移除订阅设备"
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </button>
                  </div>
                );
              })}
            </div>
          </div>
        ) : null}

        {/* Collapsible CLI / API Push Guide */}
        <div className="rounded-[var(--radius-md)] border border-[var(--t-border-subtle)] bg-[var(--t-bg-surface)]">
          <button
            type="button"
            onClick={() => setShowAPI((v) => !v)}
            className="flex w-full items-center justify-between px-4 py-3 text-[var(--font-size-meta)] font-medium text-[var(--t-text-primary)]"
          >
            <span className="flex items-center gap-2">
              <Terminal className="h-4 w-4 text-[var(--t-text-secondary)]" />
              <span>通过 CLI / HTTP API 发送通知</span>
            </span>
            <span className="text-xs text-[var(--t-accent)]">{showAPI ? '收起' : '展开示例'}</span>
          </button>
          {showAPI && (
            <div className="space-y-3 border-t border-[var(--t-border-subtle)] p-3.5">
              <CodeSnippet label="Mac / 宿主机一键推送" code={cliSample} />
              <CodeSnippet label="任意脚本 HTTP Webhook 调用" code={curlSample} />
            </div>
          )}
        </div>
      </div>
    </GlassSheet>
  );
}

function CodeSnippet({ label, code }: { label: string; code: string }) {
  return (
    <div className="overflow-hidden rounded-[var(--radius-sm)] border border-[var(--t-border-subtle)] bg-[var(--t-bg-subtle)]">
      <div className="flex items-center justify-between border-b border-[var(--t-border-subtle)] px-3 py-1.5">
        <span className="text-xs font-medium text-[var(--t-text-secondary)]">{label}</span>
        <button
          type="button"
          onClick={() => void copyText(code, '已复制命令')}
          className="inline-flex items-center gap-1 text-xs font-medium text-[var(--t-accent)]"
        >
          <Copy className="h-3 w-3" />
          <span>复制</span>
        </button>
      </div>
      <pre className="overflow-x-auto p-3 font-mono text-xs leading-relaxed text-[var(--t-text-primary)]">{code}</pre>
    </div>
  );
}

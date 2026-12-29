import { useCallback, useEffect, useState } from 'react';
import { Laptop, LogOut, Smartphone } from 'lucide-react';
import { toast } from 'sonner';
import { GlassSheet } from '../components/GlassSheet';
import { api, fmtTime } from '../lib/api';
import { useKeyway } from '../lib/store';
import type { UserSession } from '../lib/types';

export function SessionsSheet({ open, onOpenChange }: { open: boolean; onOpenChange: (v: boolean) => void }) {
  const { confirm } = useKeyway();
  const [items, setItems] = useState<UserSession[]>([]);
  const [loading, setLoading] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const data = await api<{ sessions?: UserSession[] }>('/_/api/sessions');
      setItems(data.sessions || []);
    } catch (err: any) {
      toast.error(`加载设备会话失败：${err.message}`);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    if (open) void load();
  }, [open, load]);

  const kick = async (s: UserSession) => {
    const ok = await confirm({
      title: s.current ? '退出当前设备' : `下线「${s.device_label || s.ip}」`,
      message: s.current
        ? '将清除当前浏览器登录状态并跳转至登录页。'
        : '该设备的登录态将立即失效，下次访问需重新验证身份。',
      confirmLabel: s.current ? '退出登录' : '确认下线',
      danger: true
    });
    if (!ok) return;
    try {
      const res = await api<{ self_revoked?: boolean }>(`/_/api/sessions/${encodeURIComponent(s.id)}`, {
        method: 'DELETE'
      });
      if (res.self_revoked) {
        window.location.href = '/_/auth/login';
        return;
      }
      toast.success('已下线该设备');
      await load();
    } catch (err: any) {
      toast.error(err.message);
    }
  };

  const revokeAll = async () => {
    const ok = await confirm({
      title: '吊销全部登录会话',
      message: '所有设备（含当前设备）都将立即退出登录，需要重新验证身份。',
      confirmLabel: '吊销全部',
      danger: true
    });
    if (!ok) return;
    try {
      await api('/_/api/account/revoke-sessions', { method: 'POST' });
      window.location.href = '/_/auth/login';
    } catch (err: any) {
      toast.error(err.message);
    }
  };

  return (
    <GlassSheet
      open={open}
      onOpenChange={onOpenChange}
      title="活跃设备会话"
      subtitle="逐台管理已登录设备，支持单台踢下线"
      footer={
        <button
          type="button"
          onClick={() => void revokeAll()}
          className="flex h-10 w-full items-center justify-center gap-2 rounded-[var(--radius-sm)] border border-red-500/25 bg-red-500/8 text-sm font-medium text-[var(--t-danger)] transition-colors hover:bg-red-500/15"
        >
          <LogOut className="h-4 w-4" />
          <span>吊销全部设备会话</span>
        </button>
      }
    >
      <div className="overflow-hidden rounded-[var(--radius-md)] border border-[var(--t-border-subtle)] bg-[var(--t-bg-surface)]">
        {loading ? (
          <div className="p-5 text-center text-[var(--font-size-meta)] text-[var(--t-text-muted)]">正在加载…</div>
        ) : items.length === 0 ? (
          <div className="p-5 text-center text-[var(--font-size-meta)] text-[var(--t-text-muted)]">暂无追踪中的设备会话</div>
        ) : (
          items.map((s) => {
            const isMob = /iphone|ipad|android|mobile/i.test(s.user_agent || '');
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
                      <span className="truncate">{s.device_label || '浏览器会话'}</span>
                      {s.current && (
                        <span className="rounded-[var(--radius-xs)] bg-[var(--t-accent-soft)] px-1.5 py-0.5 text-xs font-medium text-[var(--t-accent)]">
                          当前设备
                        </span>
                      )}
                    </div>
                    <div className="truncate font-mono text-xs text-[var(--t-text-muted)]">
                      {s.ip || '—'} · 活跃 {fmtTime(s.last_seen_at)}
                    </div>
                  </div>
                </div>
                <button
                  type="button"
                  onClick={() => void kick(s)}
                  className="shrink-0 rounded-[var(--radius-sm)] border border-red-500/25 bg-red-500/8 px-3 py-1 text-xs font-medium text-[var(--t-danger)] transition-colors hover:bg-red-500/15"
                >
                  {s.current ? '退出' : '下线'}
                </button>
              </div>
            );
          })
        )}
      </div>
    </GlassSheet>
  );
}

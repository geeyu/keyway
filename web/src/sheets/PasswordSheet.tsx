import { useState } from 'react';
import { toast } from 'sonner';
import { GlassSheet } from '../components/GlassSheet';
import { api } from '../lib/api';

export function PasswordSheet({ open, onOpenChange }: { open: boolean; onOpenChange: (v: boolean) => void }) {
  const [cur, setCur] = useState('');
  const [nextPw, setNextPw] = useState('');
  const [cfm, setCfm] = useState('');
  const [err, setErr] = useState('');
  const [saving, setSaving] = useState(false);

  const reset = () => {
    setCur('');
    setNextPw('');
    setCfm('');
    setErr('');
  };

  const handleSubmit = async (e?: React.FormEvent) => {
    e?.preventDefault();
    setErr('');
    if (!cur) return setErr('请输入当前密码');
    if (nextPw.length < 8) return setErr('新密码长度至少需要 8 位');
    if (nextPw !== cfm) return setErr('两次输入的新密码不一致');
    setSaving(true);
    try {
      await api('/_/api/account/password', {
        method: 'PUT',
        body: { current_password: cur, new_password: nextPw }
      });
      toast.success('密码已更新，其余设备会话已自动失效');
      reset();
      onOpenChange(false);
    } catch (e: any) {
      setErr(e.message || '更新密码失败');
    } finally {
      setSaving(false);
    }
  };

  return (
    <GlassSheet
      open={open}
      onOpenChange={(v) => {
        if (!v) reset();
        onOpenChange(v);
      }}
      title="修改登录密码"
      subtitle="保存后其他已登录设备的会话将自动失效"
      maxWidthClass="max-w-[var(--kw-modal-w-sm)]"
      footer={
        <div className="flex justify-end gap-2">
          <button
            type="button"
            onClick={() => onOpenChange(false)}
            className="kw-btn-sec h-9 px-3.5 text-[var(--font-size-meta)]"
          >
            取消
          </button>
          <button
            type="button"
            disabled={saving}
            onClick={() => void handleSubmit()}
            className="kw-btn-primary h-9 px-4 text-[var(--font-size-meta)]"
          >
            {saving ? '保存中…' : '更新密码'}
          </button>
        </div>
      }
    >
      <form onSubmit={(e) => void handleSubmit(e)} className="space-y-3.5">
        {err && (
          <div className="rounded-[var(--radius-md)] border border-red-500/25 bg-red-500/10 px-3.5 py-2.5 text-[var(--font-size-meta)] text-red-600 dark:text-red-400">
            {err}
          </div>
        )}
        <div className="space-y-1.5">
          <label htmlFor="kw-pw-cur" className="text-[var(--font-size-meta)] font-medium text-[var(--kw-text)]">当前密码</label>
          <input
            id="kw-pw-cur"
            type="password"
            autoComplete="current-password"
            className="kw-input"
            value={cur}
            onChange={(e) => setCur(e.target.value)}
          />
        </div>
        <div className="space-y-1.5">
          <label htmlFor="kw-pw-new" className="text-[var(--font-size-meta)] font-medium text-[var(--kw-text)]">新密码</label>
          <input
            id="kw-pw-new"
            type="password"
            autoComplete="new-password"
            className="kw-input"
            placeholder="至少 8 位字符"
            value={nextPw}
            onChange={(e) => setNextPw(e.target.value)}
          />
        </div>
        <div className="space-y-1.5">
          <label htmlFor="kw-pw-cfm" className="text-[var(--font-size-meta)] font-medium text-[var(--kw-text)]">确认新密码</label>
          <input
            id="kw-pw-cfm"
            type="password"
            autoComplete="new-password"
            className="kw-input"
            placeholder="再次输入新密码"
            value={cfm}
            onChange={(e) => setCfm(e.target.value)}
          />
        </div>
      </form>
    </GlassSheet>
  );
}

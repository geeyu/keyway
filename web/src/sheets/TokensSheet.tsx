import { useCallback, useEffect, useState } from 'react';
import { Copy, KeyRound, Plus, Trash2 } from 'lucide-react';
import { toast } from 'sonner';
import { GlassSheet } from '../components/GlassSheet';
import { SelectMenu } from '../components/SelectMenu';
import { Switch } from '../components/Switch';
import { api, copyText, fmtTime, publicOrigin } from '../lib/api';
import { useKeyway } from '../lib/store';
import type { AccessToken } from '../lib/types';

const EXPIRE_PRESETS = [
  { label: '30 天', val: '30' },
  { label: '90 天', val: '90' },
  { label: '365 天', val: '365' },
  { label: '永不过期', val: '0' }
];

export function TokensSheet({ open, onOpenChange }: { open: boolean; onOpenChange: (v: boolean) => void }) {
  const { services, settings, confirm } = useKeyway();
  const [items, setItems] = useState<AccessToken[]>([]);
  const [loading, setLoading] = useState(false);
  const [creatingMode, setCreatingMode] = useState(false);

  const [name, setName] = useState('');
  const [serviceId, setServiceId] = useState('');
  const [expireDays, setExpireDays] = useState('90');
  const [allowWS, setAllowWS] = useState(true);
  const [submitting, setSubmitting] = useState(false);
  const [created, setCreated] = useState<{ token: AccessToken; raw: string } | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const data = await api<{ tokens?: AccessToken[] }>('/_/api/tokens');
      setItems(data.tokens || []);
    } catch (err: any) {
      toast.error(`加载令牌失败：${err.message}`);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    if (open) {
      setCreatingMode(false);
      setCreated(null);
      void load();
    }
  }, [open, load]);

  const svcNames = new Map(services.map((s) => [s.id, s.name]));

  const handleCreate = async () => {
    if (!name.trim()) {
      toast.error('请填写令牌名称');
      return;
    }
    setSubmitting(true);
    try {
      const data = await api<{ token: AccessToken; raw_token: string }>('/_/api/tokens', {
        method: 'POST',
        body: {
          name: name.trim(),
          service_id: serviceId,
          allow_ws: allowWS,
          expire_days: Math.max(0, Number(expireDays) || 0)
        }
      });
      setCreated({ token: data.token, raw: data.raw_token });
      setName('');
      setCreatingMode(false);
      toast.success('访问令牌已生成');
      await load();
    } catch (err: any) {
      toast.error(err.message);
    } finally {
      setSubmitting(false);
    }
  };

  const handleRevoke = async (tok: AccessToken) => {
    const ok = await confirm({
      title: `吊销令牌「${tok.name}」`,
      message: '使用该令牌的客户端请求与 WebSocket 连接将立即被拒绝。',
      confirmLabel: '吊销令牌',
      danger: true
    });
    if (!ok) return;
    try {
      await api(`/_/api/tokens/${encodeURIComponent(tok.id)}`, { method: 'DELETE' });
      toast.success(`已吊销 ${tok.name}`);
      await load();
    } catch (err: any) {
      toast.error(err.message);
    }
  };

  return (
    <GlassSheet
      open={open}
      onOpenChange={onOpenChange}
      title="访问令牌"
      subtitle="供 CLI、Webhook 或脚本直连代理服务（Bearer / ?token=）"
    >
      <div className="space-y-4">
        {created && (
          <div className="space-y-2.5 rounded-[var(--radius-md)] border border-[var(--t-border-control)] bg-[var(--t-bg-subtle)] p-3.5">
            <div className="text-[var(--font-size-meta)] font-medium text-[var(--t-text-primary)]">
              令牌「{created.token.name}」已创建（仅展示本次明文）
            </div>
            <div className="flex items-center gap-2 rounded-[var(--radius-sm)] border border-[var(--t-border-subtle)] bg-[var(--t-bg-surface)] p-2.5">
              <code className="min-w-0 flex-1 break-all font-mono text-xs text-[var(--t-text-primary)]">{created.raw}</code>
              <button
                type="button"
                onClick={() => void copyText(created.raw, '已复制访问令牌')}
                className="kw-btn-primary h-8 shrink-0 px-3 text-xs"
              >
                <Copy className="h-3.5 w-3.5" />
                <span>复制</span>
              </button>
            </div>
            <button
              type="button"
              onClick={() => {
                const targetSvc = services.find((s) => s.id === created.token.service_id);
                const p = targetSvc ? `/p${targetSvc.path}/` : '/p/<service>/';
                void copyText(`curl -H "Authorization: Bearer ${created.raw}" ${publicOrigin(settings)}${p}`, '已复制 curl 示例');
              }}
              className="text-xs font-medium text-[var(--t-accent)] underline"
            >
              复制 curl 调用示例
            </button>
          </div>
        )}

        {creatingMode ? (
          <div className="space-y-3 rounded-[var(--radius-md)] border border-[var(--t-border-subtle)] bg-[var(--t-bg-surface)] p-4">
            <div className="space-y-1.5">
              <label htmlFor="kw-tok-name" className="text-[var(--font-size-meta)] font-medium text-[var(--kw-text)]">令牌名称 *</label>
              <input
                id="kw-tok-name"
                type="text"
                className="kw-input"
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder="例如 CI Webhook、手机快捷指令"
              />
            </div>
            <div className="space-y-1.5">
              <span className="block text-[var(--font-size-meta)] font-medium text-[var(--kw-text)]">作用范围</span>
              <SelectMenu
                ariaLabel="令牌作用范围"
                size="md"
                fullWidth
                value={serviceId}
                onChange={setServiceId}
                options={[
                  { value: '', label: '全部服务（仅限代理与推送）' },
                  ...services.map((s) => ({ value: s.id, label: `${s.name} (/p${s.path}/)` }))
                ]}
              />
            </div>
            <div className="space-y-1.5">
              <label htmlFor="kw-tok-exp" className="text-[var(--font-size-meta)] font-medium text-[var(--kw-text)]">有效期（天）</label>
              <div className="grid grid-cols-4 gap-1.5">
                {EXPIRE_PRESETS.map((p) => (
                  <button
                    key={p.val}
                    type="button"
                    onClick={() => setExpireDays(p.val)}
                    className={`h-8 rounded-full border px-2 text-xs font-medium transition-colors ${
                      expireDays === p.val
                        ? 'kw-btn-primary border-transparent'
                        : 'kw-btn-sec text-[var(--color-text-secondary)]'
                    }`}
                  >
                    {p.label}
                  </button>
                ))}
              </div>
              <input
                id="kw-tok-exp"
                type="number"
                min={0}
                className="kw-input font-mono"
                value={expireDays}
                onChange={(e) => setExpireDays(e.target.value)}
                placeholder="0 表示永不过期"
              />
            </div>
            <div className="flex items-center justify-between pt-1">
              <span className="text-[var(--font-size-meta)] font-medium text-[var(--t-text-primary)]">允许 WebSocket 升级</span>
              <Switch checked={allowWS} onChange={() => setAllowWS((v) => !v)} ariaLabel="允许 WebSocket 升级" />
            </div>
            <div className="flex justify-end gap-2 pt-2">
              <button
                type="button"
                onClick={() => setCreatingMode(false)}
                className="kw-btn-sec h-9 px-3.5 text-[var(--font-size-meta)]"
              >
                取消
              </button>
              <button
                type="button"
                disabled={submitting}
                onClick={() => void handleCreate()}
                className="kw-btn-primary h-9 px-4 text-[var(--font-size-meta)]"
              >
                {submitting ? '生成中…' : '生成令牌'}
              </button>
            </div>
          </div>
        ) : (
          <button
            type="button"
            onClick={() => setCreatingMode(true)}
            className="kw-btn-primary h-10 w-full rounded-[var(--radius-sm)] text-sm"
          >
            <Plus className="h-4 w-4" />
            <span>新建访问令牌</span>
          </button>
        )}

        <div className="overflow-hidden rounded-[var(--radius-md)] border border-[var(--t-border-subtle)] bg-[var(--t-bg-surface)]">
          {loading ? (
            <div className="p-5 text-center text-[var(--font-size-meta)] text-[var(--t-text-muted)]">正在加载…</div>
          ) : items.length === 0 ? (
            <div className="p-5 text-center text-[var(--font-size-meta)] text-[var(--t-text-muted)]">尚未创建访问令牌</div>
          ) : (
            items.map((t) => {
              const scope = t.service_id ? svcNames.get(t.service_id) || t.service_id : '全部服务';
              return (
                <div
                  key={t.id}
                  className="flex items-center justify-between gap-3 border-b border-[var(--t-border-subtle)] px-4 py-3 last:border-b-0"
                >
                  <div className="flex min-w-0 items-center gap-3">
                    <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-[var(--radius-sm)] bg-[var(--t-bg-subtle)] text-[var(--t-text-secondary)]">
                      <KeyRound className="h-4 w-4" />
                    </span>
                    <div className="min-w-0">
                      <div className="truncate text-sm font-medium text-[var(--t-text-primary)]">{t.name}</div>
                      <div className="truncate font-mono text-xs text-[var(--t-text-muted)]">
                        {scope} · {t.expires_at ? `过期 ${fmtTime(t.expires_at)}` : '永不过期'}
                      </div>
                    </div>
                  </div>
                  <button
                    type="button"
                    onClick={() => void handleRevoke(t)}
                    className="flex h-8 w-8 shrink-0 items-center justify-center rounded-[var(--radius-sm)] text-[var(--t-danger)] transition-colors hover:bg-red-500/10"
                    aria-label="吊销令牌"
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                  </button>
                </div>
              );
            })
          )}
        </div>
      </div>
    </GlassSheet>
  );
}

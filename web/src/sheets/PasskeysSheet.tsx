import { useCallback, useEffect, useState } from 'react';
import { Fingerprint, Plus, Trash2 } from 'lucide-react';
import { toast } from 'sonner';
import { GlassSheet } from '../components/GlassSheet';
import { api, b64urlToBuf, bufToB64url, fmtTime, isRawIPHostname } from '../lib/api';
import { useKeyway } from '../lib/store';
import type { PasskeyItem } from '../lib/types';

export function PasskeysSheet({ open, onOpenChange }: { open: boolean; onOpenChange: (v: boolean) => void }) {
  const { settings, confirm } = useKeyway();
  const [items, setItems] = useState<PasskeyItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [name, setName] = useState('');
  const [enrolling, setEnrolling] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const data = await api<{ passkeys?: PasskeyItem[] }>('/_/api/passkeys');
      setItems(data.passkeys || []);
    } catch (err: any) {
      toast.error(`加载 Passkey 失败：${err.message}`);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    if (open) void load();
  }, [open, load]);

  const rawIP = isRawIPHostname(window.location.hostname);
  const noWebAuthn = !(window.PublicKeyCredential && navigator.credentials && navigator.credentials.create);
  const unsupported = rawIP || noWebAuthn;
  const pubOrigin = (settings.public_origin || '').replace(/\/+$/, '');

  const handleEnroll = async () => {
    if (unsupported) return;
    setEnrolling(true);
    try {
      const begin = await api<{ ceremony_id: string; options: { publicKey: any } }>('/_/api/passkeys/begin', {
        method: 'POST'
      });
      const pk = begin.options.publicKey;
      pk.challenge = b64urlToBuf(pk.challenge);
      if (pk.user?.id) pk.user.id = b64urlToBuf(pk.user.id);
      if (Array.isArray(pk.excludeCredentials)) {
        pk.excludeCredentials = pk.excludeCredentials.map((c: any) => ({ ...c, id: b64urlToBuf(c.id) }));
      }
      const cred = (await navigator.credentials.create({ publicKey: pk })) as PublicKeyCredential | null;
      if (!cred) throw new Error('已取消设备验证');
      const att = cred.response as AuthenticatorAttestationResponse;
      const resp: Record<string, unknown> = {
        attestationObject: bufToB64url(att.attestationObject),
        clientDataJSON: bufToB64url(att.clientDataJSON)
      };
      if (typeof att.getTransports === 'function') resp.transports = att.getTransports();
      await api('/_/api/passkeys/finish', {
        method: 'POST',
        body: {
          name: name.trim(),
          ceremony_id: begin.ceremony_id,
          credential: { id: cred.id, rawId: bufToB64url(cred.rawId), type: cred.type, response: resp }
        }
      });
      setName('');
      toast.success('Passkey 绑定成功');
      await load();
    } catch (err: any) {
      if (err?.name === 'NotAllowedError') toast.error('已取消或设备验证超时');
      else toast.error(err?.message || '绑定失败');
    } finally {
      setEnrolling(false);
    }
  };

  const handleDelete = async (pk: PasskeyItem) => {
    const ok = await confirm({
      title: `移除 Passkey「${pk.name}」`,
      message: '移除后该设备将无法使用指纹或面容一键登录，仍可使用密码与两步验证。',
      confirmLabel: '移除 Passkey',
      danger: true
    });
    if (!ok) return;
    try {
      await api(`/_/api/passkeys/${encodeURIComponent(pk.id)}`, { method: 'DELETE' });
      toast.success(`已移除 ${pk.name}`);
      await load();
    } catch (err: any) {
      toast.error(err.message);
    }
  };

  return (
    <GlassSheet
      open={open}
      onOpenChange={onOpenChange}
      title="Passkey 生物识别"
      subtitle="Face ID / Touch ID 一键免密登录，无需手输动态码"
    >
      <div className="space-y-4">
        <div className="flex items-center gap-3 rounded-[var(--radius-sm)] border border-[var(--t-border-subtle)] bg-[var(--t-bg-canvas)] p-3.5">
          <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-[var(--radius-sm)] border border-[var(--t-border-subtle)] bg-white text-[var(--color-text-primary)]">
            <Fingerprint className="h-5 w-5" strokeWidth={1.75} />
          </span>
          <p className="text-[var(--font-size-meta)] leading-relaxed text-[var(--t-text-secondary)]">
            绑定本机硬件安全密钥后，在登录页直接刷面容或指纹即可进入控制台。
          </p>
        </div>

        {unsupported ? (
          <div className="rounded-[var(--radius-lg)] border border-red-500/25 bg-red-500/10 p-3.5 text-[var(--font-size-meta)] leading-relaxed text-red-600 dark:text-red-400">
            {rawIP
              ? `WebAuthn 仅支持域名或 localhost，当前正在通过纯 IP（${window.location.hostname}）访问。`
              : '当前浏览器不支持 WebAuthn Passkey（请使用 HTTPS 公网域名）。'}
            {rawIP && pubOrigin && (
              <a href={`${pubOrigin}/#me`} className="ml-2 font-semibold text-blue-600 underline dark:text-blue-400">
                前往公网域名绑定
              </a>
            )}
          </div>
        ) : (
          <div className="flex gap-2">
            <input
              type="text"
              className="kw-input flex-1"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="设备备注（如 iPhone Face ID）"
            />
            <button
              type="button"
              disabled={enrolling}
              onClick={() => void handleEnroll()}
              className="kw-btn-primary h-10 shrink-0 px-4 text-[var(--font-size-meta)] md:h-[var(--size-control-md)]"
            >
              <Plus className="h-4 w-4" />
              <span>{enrolling ? '验证中…' : '绑定'}</span>
            </button>
          </div>
        )}

        <div className="overflow-hidden rounded-[var(--radius-md)] border border-[var(--t-border-subtle)] bg-[var(--t-bg-surface)]">
          {loading ? (
            <div className="p-5 text-center text-[var(--font-size-meta)] text-[var(--t-text-muted)]">正在加载…</div>
          ) : items.length === 0 ? (
            <div className="p-5 text-center text-[var(--font-size-meta)] text-[var(--t-text-muted)]">尚未绑定任何 Passkey 设备</div>
          ) : (
            items.map((pk) => (
              <div
                key={pk.id}
                className="flex items-center justify-between gap-3 border-b border-[var(--t-border-subtle)] px-4 py-3 last:border-b-0"
              >
                <div className="flex min-w-0 items-center gap-3">
                  <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-[var(--radius-sm)] bg-[var(--t-bg-subtle)] text-[var(--t-text-secondary)]">
                    <Fingerprint className="h-4 w-4" />
                  </span>
                  <div className="min-w-0">
                    <div className="truncate text-sm font-medium text-[var(--t-text-primary)]">{pk.name || '未命名 Passkey'}</div>
                    <div className="truncate font-mono text-xs text-[var(--t-text-muted)]">
                      {pk.last_used_at ? `最近使用 ${fmtTime(pk.last_used_at)}` : `绑定于 ${fmtTime(pk.created_at)}`}
                    </div>
                  </div>
                </div>
                <button
                  type="button"
                  onClick={() => void handleDelete(pk)}
                  className="flex h-8 w-8 shrink-0 items-center justify-center rounded-[var(--radius-sm)] text-[var(--t-danger)] transition-colors hover:bg-red-500/10"
                  aria-label="移除 Passkey"
                >
                  <Trash2 className="h-3.5 w-3.5" />
                </button>
              </div>
            ))
          )}
        </div>
      </div>
    </GlassSheet>
  );
}

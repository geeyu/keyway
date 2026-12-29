import { useEffect, useState } from 'react';
import { ChevronDown } from 'lucide-react';
import { AnimatePresence, motion } from 'motion/react';
import { toast } from 'sonner';
import { GlassSheet } from '../components/GlassSheet';
import { SelectMenu } from '../components/SelectMenu';
import { api } from '../lib/api';
import { useKeyway } from '../lib/store';
import type { Settings } from '../lib/types';

export type SettingsSection = 'gateway' | null;

const TTL_PRESETS = [
  { label: '12 小时', val: '43200' },
  { label: '24 小时', val: '86400' },
  { label: '7 天', val: '604800' },
  { label: '30 天', val: '2592000' }
];

export function SettingsEditSheet({
  section,
  onClose
}: {
  section: SettingsSection;
  onClose: () => void;
}) {
  const { settings, services, updateSettingsLocal } = useKeyway();
  const [saving, setSaving] = useState(false);
  const [err, setErr] = useState('');
  const [advOpen, setAdvOpen] = useState(false);

  // Core gateway settings
  const [siteTitle, setSiteTitle] = useState('');
  const [publicOrigin, setPublicOrigin] = useState('');
  const [sessionTTL, setSessionTTL] = useState('86400');

  // Advanced proxy & SSO settings (collapsed by default)
  const [defaultSvc, setDefaultSvc] = useState('');
  const [trustedProxy, setTrustedProxy] = useState('');
  const [ssoHeader, setSsoHeader] = useState('');
  const [ssoSecret, setSsoSecret] = useState('');

  useEffect(() => {
    if (!section) return;
    setErr('');
    setAdvOpen(false);
    setSiteTitle(settings.site_title || 'Keyway');
    setPublicOrigin(settings.public_origin || '');
    setSessionTTL(String(settings.session_ttl || 86400));
    setDefaultSvc(settings.default_service_id || '');
    setTrustedProxy(settings.trusted_proxy || '');
    setSsoHeader(settings.sso_user_header || '');
    setSsoSecret('');
  }, [section, settings]);

  const handleSave = async () => {
    if (!section) return;
    setErr('');
    const ttl = Number(sessionTTL);
    if (!Number.isInteger(ttl) || ttl < 300 || ttl > 2592000) {
      return setErr('登录有效期必须在 5 分钟至 30 天之间');
    }
    const patch: Record<string, unknown> = {
      site_title: siteTitle.trim(),
      public_origin: publicOrigin.trim(),
      default_service_id: defaultSvc,
      trusted_proxy: trustedProxy.trim(),
      session_ttl: ttl,
      sso_user_header: ssoHeader.trim()
    };
    if (ssoSecret.trim()) patch.sso_hmac_secret = ssoSecret.trim();

    setSaving(true);
    try {
      const data = await api<{ settings?: Settings }>('/_/api/settings', { method: 'PUT', body: patch });
      if (data.settings) updateSettingsLocal(data.settings);
      toast.success('网关设置已保存');
      onClose();
    } catch (e: any) {
      setErr(e.message || '保存失败');
    } finally {
      setSaving(false);
    }
  };

  return (
    <GlassSheet
      open={Boolean(section)}
      onOpenChange={(v) => {
        if (!v) onClose();
      }}
      title="网关与域名设置"
      maxWidthClass="max-w-[var(--kw-modal-w-md)]"
      footer={
        <button
          type="button"
          disabled={saving}
          onClick={() => void handleSave()}
          className="kw-btn-primary h-10 w-full rounded-[var(--radius-sm)] text-sm"
        >
          {saving ? '保存中…' : '保存修改'}
        </button>
      }
    >
      <div className="space-y-4">
        {err && (
          <div className="rounded-[var(--radius-md)] border border-red-500/25 bg-red-500/10 px-3.5 py-2.5 text-[var(--font-size-meta)] text-red-600 dark:text-red-400">
            {err}
          </div>
        )}

        <div className="space-y-1.5">
          <label htmlFor="kw-set-title" className="text-[var(--font-size-meta)] font-semibold text-[var(--kw-text)]">网关名称</label>
          <input
            id="kw-set-title"
            type="text"
            className="kw-input"
            value={siteTitle}
            onChange={(e) => setSiteTitle(e.target.value)}
            placeholder="例如 个人服务网关"
          />
        </div>

        <div className="space-y-1.5">
          <label htmlFor="kw-set-origin" className="text-[var(--font-size-meta)] font-semibold text-[var(--kw-text)]">公网域名</label>
          <input
            id="kw-set-origin"
            type="url"
            className="kw-input font-mono"
            value={publicOrigin}
            onChange={(e) => setPublicOrigin(e.target.value)}
            placeholder="https://gateway.example.com"
          />
          <p className="text-xs text-[var(--kw-text-3)]">用于生成分享链接、Passkey 域名校验与桌面 App 入口。</p>
        </div>

        <div className="space-y-2">
          <div className="text-[var(--font-size-meta)] font-medium text-[var(--t-text-primary)]">登录免密保持时长</div>
          <div className="grid grid-cols-4 gap-0.5 rounded-[var(--radius-sm)] border border-[var(--t-border-subtle)] bg-[var(--t-bg-subtle)] p-0.5">
            {TTL_PRESETS.map((p) => {
              const active = sessionTTL === p.val;
              return (
                <button
                  key={p.val}
                  type="button"
                  onClick={() => setSessionTTL(p.val)}
                  className={`h-8 rounded-[var(--radius-sm)] text-xs font-medium transition-colors ${
                    active
                      ? 'bg-[var(--t-bg-surface)] text-[var(--t-text-primary)] shadow-[var(--t-shadow-sm)]'
                      : 'text-[var(--t-text-secondary)] hover:text-[var(--t-text-primary)]'
                  }`}
                >
                  {p.label}
                </button>
              );
            })}
          </div>
        </div>

        {/* Progressive Advanced Proxy & SSO */}
        <div className="overflow-hidden rounded-[var(--radius-md)] border border-[var(--t-border-subtle)] bg-[var(--t-bg-surface)]">
          <button
            type="button"
            onClick={() => setAdvOpen((v) => !v)}
            className="flex h-11 w-full items-center justify-between px-4 text-[var(--font-size-meta)] font-medium text-[var(--kw-text-2)]"
          >
            <span>高级网络策略与 SSO 透传</span>
            <ChevronDown className={`h-4 w-4 transition-transform ${advOpen ? 'rotate-180' : ''}`} />
          </button>
          <AnimatePresence initial={false}>
            {advOpen && (
              <motion.div
                initial={{ opacity: 0, height: 0 }}
                animate={{ opacity: 1, height: 'auto' }}
                exit={{ opacity: 0, height: 0 }}
                transition={{ duration: 0.18 }}
                className="overflow-hidden border-t border-[var(--kw-hairline)]"
              >
                <div className="space-y-3.5 p-4">
                  <div className="space-y-1">
                    <label htmlFor="kw-set-cidr" className="text-[var(--font-size-meta)] font-medium text-[var(--kw-text-2)]">可信反代网段 (CIDR)</label>
                    <input
                      id="kw-set-cidr"
                      type="text"
                      className="kw-input font-mono"
                      value={trustedProxy}
                      onChange={(e) => setTrustedProxy(e.target.value)}
                      placeholder="127.0.0.1/32, 100.64.0.0/10"
                    />
                  </div>
                  <div className="space-y-1">
                    <span className="block text-[var(--font-size-meta)] font-medium text-[var(--kw-text-2)]">默认根路径兜底服务</span>
                    <SelectMenu
                      ariaLabel="默认根路径兜底服务"
                      size="md"
                      fullWidth
                      value={defaultSvc}
                      onChange={setDefaultSvc}
                      options={[
                        { value: '', label: '不设置（按 Referer / Cookie 自动路由）' },
                        ...services.map((s) => ({ value: s.id, label: `${s.name} (/p${s.path}/)` }))
                      ]}
                    />
                  </div>
                  <div className="space-y-1">
                    <label htmlFor="kw-set-sso-hdr" className="text-[var(--font-size-meta)] font-medium text-[var(--kw-text-2)]">SSO 用户名请求头</label>
                    <input
                      id="kw-set-sso-hdr"
                      type="text"
                      className="kw-input font-mono"
                      value={ssoHeader}
                      onChange={(e) => setSsoHeader(e.target.value)}
                      placeholder="例如 X-Authenticated-User（留空关闭）"
                    />
                  </div>
                  <div className="space-y-1">
                    <label htmlFor="kw-set-sso-sec" className="text-[var(--font-size-meta)] font-medium text-[var(--kw-text-2)]">SSO HMAC 签名密钥</label>
                    <input
                      id="kw-set-sso-sec"
                      type="password"
                      className="kw-input"
                      value={ssoSecret}
                      onChange={(e) => setSsoSecret(e.target.value)}
                      placeholder={settings.sso_hmac_set ? '已配置，留空保持不变' : '可选签名密钥'}
                    />
                  </div>
                </div>
              </motion.div>
            )}
          </AnimatePresence>
        </div>
      </div>
    </GlassSheet>
  );
}

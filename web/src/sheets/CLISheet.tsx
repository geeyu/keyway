import { Copy } from 'lucide-react';
import { GlassSheet } from '../components/GlassSheet';
import { copyText } from '../lib/api';

const BLOCKS = [
  {
    label: '向手机发送原生系统推送通知（替代 Bark）',
    cmd: 'keyway remote notify --title "构建完成" --body "点击直达服务" --url "/"\ncurl -X POST https://gateway.example.com/_/api/push/notify \\\n  -H "Authorization: Bearer <ACCESS_TOKEN>" \\\n  -d \'{"title":"任务完成","body":"全部测试通过","url":"/"}\''
  },
  {
    label: 'Mac 本机服务一键共享到公网（私有 ngrok）',
    cmd: 'keyway expose 5173 --path /demo --access public\nkeyway expose 3000 --path /preview --share 1h'
  },
  {
    label: '远程管理网关服务与监听端口',
    cmd: 'keyway remote ls\nkeyway remote ports\nkeyway remote add --name "Dev" --port 8080 --access lan'
  },
  {
    label: '宿主机直接注册服务 / 签发临时分享',
    cmd: 'keyway service add --name "My App" --port 8080 --path /myapp --access lan\nkeyway share create --service my-app --ttl 1h --max-uses 5'
  },
  {
    label: '应急重置密码或两步验证',
    cmd: 'keyway passwd\nkeyway 2fa-reset'
  }
];

export function CLISheet({ open, onOpenChange }: { open: boolean; onOpenChange: (v: boolean) => void }) {
  return (
    <GlassSheet
      open={open}
      onOpenChange={onOpenChange}
      title="CLI 运维速查"
      subtitle="在 Mac 或宿主机终端运行即可实时热同步"
    >
      <div className="space-y-3">
        {BLOCKS.map((b) => (
          <div
            key={b.label}
            className="overflow-hidden rounded-[var(--radius-md)] border border-[var(--t-border-subtle)] bg-[var(--t-bg-surface)]"
          >
            <div className="flex items-center justify-between gap-2 border-b border-[var(--t-border-subtle)] px-3.5 py-2">
              <span className="text-xs font-medium text-[var(--t-text-secondary)]">{b.label}</span>
              <button
                type="button"
                onClick={() => void copyText(b.cmd, '已复制命令')}
                className="kw-btn-ghost h-7 shrink-0 px-2 text-xs"
              >
                <Copy className="h-3 w-3" />
                <span>复制</span>
              </button>
            </div>
            <pre className="overflow-x-auto bg-[var(--t-bg-subtle)] p-3.5 font-mono text-xs leading-relaxed text-[var(--t-text-primary)]">
              {b.cmd}
            </pre>
          </div>
        ))}
      </div>
    </GlassSheet>
  );
}

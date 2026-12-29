import { useEffect, useState } from 'react';
import { Database, Download, FileJson } from 'lucide-react';
import { GlassSheet } from '../components/GlassSheet';
import { api, boot, fmtBytes, fmtNum } from '../lib/api';
import type { DBStats } from '../lib/types';

export function BackupSheet({ open, onOpenChange }: { open: boolean; onOpenChange: (v: boolean) => void }) {
  const [db, setDb] = useState<DBStats | null>(null);

  useEffect(() => {
    if (!open) return;
    api<{ db?: DBStats }>('/_/api/backup/stats')
      .then((res) => setDb(res.db || null))
      .catch(() => {});
  }, [open]);

  return (
    <GlassSheet
      open={open}
      onOpenChange={onOpenChange}
      title="数据与热备份"
      subtitle="SQLite 单库 WAL 模式，支持零停机在线热快照"
    >
      <div className="space-y-4">
        <div className="grid grid-cols-2 gap-2.5">
          <StatTile label="数据库体积" value={db ? fmtBytes(db.file_bytes) : '—'} />
          <StatTile label="服务 / 令牌" value={db ? `${fmtNum(db.services)} / ${fmtNum(db.active_tokens)}` : '—'} />
          <StatTile label="审计日志" value={db ? `${fmtNum(db.audit_events)} 条` : '—'} />
          <StatTile
            label="会话 / Passkey / 推送"
            value={db ? `${db.active_sessions} / ${db.passkeys} / ${db.push_subscriptions || 0}` : '—'}
          />
        </div>

        <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
          <a
            href="/_/api/backup/config"
            download=""
            className="kw-btn-sec h-10 text-[var(--font-size-meta)]"
          >
            <FileJson className="h-4 w-4 text-[var(--t-text-secondary)]" />
            <span>导出配置 JSON</span>
          </a>
          <a
            href="/_/api/backup/db"
            download=""
            className="kw-btn-primary h-10 text-[var(--font-size-meta)]"
          >
            <Download className="h-4 w-4" />
            <span>下载 SQLite 热快照</span>
          </a>
        </div>

        <div className="rounded-[var(--radius-md)] border border-[var(--t-border-subtle)] bg-[var(--t-bg-surface)] p-3.5 text-xs leading-relaxed text-[var(--t-text-secondary)]">
          <div className="flex items-center gap-2 font-medium text-[var(--t-text-primary)]">
            <Database className="h-3.5 w-3.5 text-[var(--t-text-secondary)]" />
            <span>实例运行信息</span>
          </div>
          <div className="mt-2 space-y-1 font-mono text-xs">
            <div>版本：{boot.version || 'v2.0.0'} · 监听端口 :{boot.port}</div>
            {Array.isArray(boot.lan_origins) && boot.lan_origins.length > 0 && (
              <div className="break-all">局域网地址：{boot.lan_origins.join(', ')}</div>
            )}
            <div className="break-all">当前访问源：{window.location.origin}/</div>
          </div>
        </div>
      </div>
    </GlassSheet>
  );
}

function StatTile({ label, value }: { label: string; value: string }) {
  return (
    <div className="rounded-[var(--radius-md)] border border-[var(--t-border-subtle)] bg-[var(--t-bg-surface)] p-3.5">
      <div className="text-xs text-[var(--t-text-secondary)]">{label}</div>
      <div className="mt-1 text-lg font-semibold tracking-tight text-[var(--t-text-primary)] tabular">{value}</div>
    </div>
  );
}

import { Copy, ExternalLink, MoreHorizontal, Share2 } from 'lucide-react';
import { copyText, serviceAccessMode, servicePreferredURL, serviceProxyURL } from '../../lib/api';
import type { HealthState, Service } from '../../lib/types';
import { ServiceAvatar } from './ServiceAvatar';
import { AccessModeBadge, HealthStatusBadge } from './ServiceBadges';

export function ServiceRouteTable({
  services,
  health,
  settings,
  onOpen,
  onShare,
  onMore
}: {
  services: Service[];
  health: Record<string, HealthState>;
  settings: { public_origin?: string };
  onOpen: (svc: Service) => void;
  onShare: (svc: Service) => void;
  onMore: (svc: Service) => void;
}) {
  return (
    <div className="kw-surface overflow-x-auto rounded-[var(--radius-lg)]">
      <table className="kw-table">
        <thead>
          <tr>
            <th>服务</th>
            <th>网关路径</th>
            <th>后端目标</th>
            <th>分类</th>
            <th>访问策略</th>
            <th>状态延迟</th>
            <th className="text-right">操作</th>
          </tr>
        </thead>
        <tbody>
          {services.map((svc) => {
            const h = health[svc.id];
            const mode = serviceAccessMode(svc);
            const proxyPath = serviceProxyURL(svc);
            const preferredURL = servicePreferredURL(svc, settings);
            const backendLabel =
              svc.scheme === 'static'
                ? `static · ${svc.backend_path || '/'}`
                : `${svc.host}:${svc.port}`;
            return (
              <tr key={svc.id}>
                <td className="min-w-56">
                  <button
                    type="button"
                    onClick={() => onOpen(svc)}
                    title={svc.name}
                    className="flex w-full min-w-0 cursor-pointer items-center gap-2.5 text-left"
                  >
                    <ServiceAvatar svc={svc} size="xs" />
                    <span className="min-w-0 flex-1 truncate font-semibold text-[var(--color-text-primary)] hover:text-[var(--color-accent-primary)]">
                      {svc.name}
                    </span>
                  </button>
                </td>
                <td className="whitespace-nowrap font-mono text-xs text-[var(--color-text-secondary)]">
                  {proxyPath}
                </td>
                <td className="font-mono text-xs text-[var(--color-text-muted)] tabular">
                  <span className="block max-w-52 truncate" title={backendLabel}>
                    {backendLabel}
                  </span>
                </td>
                <td className="whitespace-nowrap kw-text-meta text-[var(--color-text-secondary)]">
                  {svc.category || '未分类'}
                </td>
                <td className="whitespace-nowrap">
                  <AccessModeBadge mode={mode} />
                </td>
                <td className="whitespace-nowrap">
                  <HealthStatusBadge health={h} compact />
                </td>
                <td className="whitespace-nowrap">
                  <div className="flex items-center justify-end gap-1">
                    <button
                      type="button"
                      onClick={() => onOpen(svc)}
                      className="kw-btn-sec h-8 rounded-full px-3 text-xs"
                    >
                      打开
                    </button>
                    <button
                      type="button"
                      onClick={() => void copyText(preferredURL, `已复制 ${svc.name} 链接`)}
                      aria-label={`复制 ${svc.name} 链接`}
                      title="复制访问链接"
                      className="kw-btn-ghost h-8 w-8 rounded-full"
                    >
                      <Copy className="h-3.5 w-3.5" />
                    </button>
                    <button
                      type="button"
                      onClick={() => onShare(svc)}
                      aria-label={`对外分享 ${svc.name}`}
                      title="对外分享 /s/"
                      className="kw-btn-ghost h-8 w-8 rounded-full"
                    >
                      <Share2 className="h-3.5 w-3.5" />
                    </button>
                    <a
                      href={proxyPath}
                      target="_blank"
                      rel="noopener noreferrer"
                      aria-label={`在新标签页打开 ${svc.name}`}
                      title="新标签页打开"
                      className="kw-btn-ghost h-8 w-8 rounded-full"
                    >
                      <ExternalLink className="h-3.5 w-3.5" />
                    </a>
                    <button
                      type="button"
                      onClick={() => onMore(svc)}
                      aria-label={`${svc.name} 更多操作`}
                      title="更多管理"
                      className="kw-btn-ghost h-8 w-8 rounded-full"
                    >
                      <MoreHorizontal className="h-4 w-4" />
                    </button>
                  </div>
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}

import { Folder, Link2 } from 'lucide-react';
import type { Service, ShareLink } from '../../lib/types';
import { GlassIconTile, ServiceAvatar } from '../service/ServiceAvatar';

export function ShareLeadIcon({ share, service }: { share: ShareLink; service?: Service }) {
  if (share.target_type === 'service' && service) {
    return (
      <div className="mt-0.5 shrink-0">
        <ServiceAvatar svc={service} size="sm" />
      </div>
    );
  }
  if (share.target_type === 'static') {
    return (
      <div className="mt-0.5 shrink-0">
        <GlassIconTile icon={Folder} tone="emerald" variant="jewel" size="sm" className="h-9 w-9" />
      </div>
    );
  }
  return (
    <div className="mt-0.5 shrink-0">
      <GlassIconTile icon={Link2} tone="sapphire" variant="jewel" size="sm" className="h-9 w-9" />
    </div>
  );
}

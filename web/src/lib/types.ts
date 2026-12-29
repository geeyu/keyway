export type AccessMode = 'private' | 'lan' | 'lan_only' | 'public';

export interface Service {
  id: string;
  name: string;
  description?: string;
  category?: string;
  scheme?: string;
  host: string;
  port: number;
  path: string;
  backend_path?: string;
  health_path?: string;
  websocket?: boolean;
  preserve_host?: boolean;
  insecure_skip_verify?: boolean;
  no_auth?: boolean;
  access_mode?: AccessMode;
  root_paths?: string[];
  bw_limit?: number;
  icon?: string;
  sort_order?: number;
}

export interface HealthState {
  status: 'up' | 'down' | 'unknown';
  latency_ms?: number;
  error?: string;
  checked_at?: string;
  history?: number[];
}

export interface ServiceStats {
  id: string;
  requests: number;
  errors: number;
  active_ws: number;
  avg_ms: number;
  bytes_out: number;
  bytes_in: number;
}

export interface StatsSnapshot {
  started_at?: string;
  uptime_seconds?: number;
  requests?: number;
  errors?: number;
  active_requests?: number;
  active_ws?: number;
  avg_ms?: number;
  bytes_out?: number;
  bytes_in?: number;
  services?: ServiceStats[];
}

export interface Settings {
  site_title?: string;
  public_origin?: string;
  trusted_proxy?: string;
  session_ttl?: number;
  default_service_id?: string;
  sso_user_header?: string;
  sso_hmac_set?: boolean;
  push_health_alerts?: boolean;
  push_login_alerts?: boolean;
}

export interface ConsoleBootData {
  site_title: string;
  username: string;
  version: string;
  port: number;
  asset_base: string;
  lan_origins?: string[];
  services: Service[];
  active_shares?: number;
  health: Record<string, HealthState>;
  stats: StatsSnapshot;
  settings: Settings;
}

export interface AuditEvent {
  id: number;
  time: string;
  action: string;
  target: string;
  result: 'ok' | 'failed' | 'denied' | string;
  ip: string;
  detail: string;
}

export interface AccessToken {
  id: string;
  name: string;
  service_id: string;
  allow_ws: boolean;
  created_at: string;
  expires_at?: string;
  last_used_at?: string;
}

export type ShareNetwork = 'public' | 'lan';
export type ShareGate = 'open' | 'secret' | 'passcode';
export type ShareCapability = 'readonly' | 'interactive' | 'realtime';
export type ShareTargetType = 'service' | 'upstream' | 'static';

export interface ShareLink {
  id: string;
  name: string;
  slug?: string;
  target_type: ShareTargetType;
  service_id?: string;
  target_path?: string;
  target_url?: string;
  network: ShareNetwork;
  gate: ShareGate;
  capability: ShareCapability;
  has_passcode: boolean;
  allow_ws: boolean;
  max_uses: number;
  used_count: number;
  created_at: string;
  expires_at?: string;
}

export interface SharePageContext {
  targetPath: string;
  pageTitle?: string;
}

export interface ShareCreatorPreset {
  targetType?: ShareTargetType;
  service?: Service | null;
  context?: SharePageContext | null;
  targetURL?: string;
  name?: string;
  slug?: string;
  network?: ShareNetwork;
  capability?: ShareCapability;
}

export interface UserSession {
  id: string;
  device_label: string;
  ip: string;
  user_agent: string;
  created_at: string;
  last_seen_at: string;
  expires_at: string;
  current: boolean;
}

export interface PasskeyItem {
  id: string;
  name: string;
  created_at: string;
  last_used_at?: string;
}

export interface PushSubscriptionItem {
  id: string;
  endpoint: string;
  device_label: string;
  user_agent: string;
  created_at: string;
  last_used_at?: string;
}

export interface ListeningPort {
  host: string;
  port: number;
  bind?: string;
  process?: string;
  suggested_name?: string;
  registered?: boolean;
  service_name?: string;
}

export interface DBStats {
  file_bytes: number;
  services: number;
  active_tokens: number;
  audit_events: number;
  active_sessions: number;
  passkeys: number;
  push_subscriptions?: number;
}

export type TabKey = 'apps' | 'shares' | 'pulse' | 'logs' | 'me';
export type ThemePref = 'system' | 'light' | 'dark';
export type MoodKey = 'mist' | 'glacier' | 'sunset' | 'obsidian';

declare global {
  interface Window {
    __KEYWAY_BOOT__?: ConsoleBootData;
  }
}

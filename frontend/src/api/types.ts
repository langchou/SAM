// TypeScript interfaces matching backend domain types.

// --- Enums / Union Types ---

export type ProbeType = 'http' | 'tcp' | 'icmp' | 'dns';

export type ServiceStatus = 'up' | 'down' | 'degraded' | 'unknown';

export type AlertRuleType = 'consecutive_failure' | 'latency_threshold' | 'sla_breach';

export type AlertStatus = 'ok' | 'firing' | 'acknowledged';

export type IncidentStatus = 'open' | 'acknowledged' | 'resolved';

export type IncidentSeverity = 'critical' | 'warning' | 'info';

export type UserRole = 'admin' | 'editor' | 'viewer';

export type Granularity = 'raw' | '5m' | '1h';

// --- Domain Models ---

export interface HTTPConfig {
  method?: string;
  headers?: Record<string, string>;
  body?: string;
  expected_status?: number;
}

export interface Service {
  id: string;
  name: string;
  description?: string;
  probe_type: ProbeType;
  target_url: string;
  probe_interval: number;
  timeout: number;
  http_config?: HTTPConfig;
  is_active: boolean;
  current_status: ServiceStatus;
  group_name?: string;
  tags?: string[];
  owner_id?: string;
  team_id?: string;
  created_at: string;
  updated_at: string;
}

export interface NotifyChannel {
  type: string;
  url?: string;
  secret?: string;
  channel?: string;
  email?: string;
}

export interface AlertRule {
  id: string;
  service_id: string;
  name: string;
  rule_type: AlertRuleType;
  config: Record<string, unknown>;
  notify_channels: NotifyChannel[];
  cooldown: number;
  is_enabled: boolean;
  created_at: string;
  updated_at: string;
}

export interface IncidentNote {
  timestamp: string;
  author: string;
  content: string;
}

export interface Incident {
  id: string;
  service_id: string;
  alert_rule_id?: string;
  title: string;
  status: IncidentStatus;
  severity: IncidentSeverity;
  started_at: string;
  acknowledged_at?: string;
  resolved_at?: string;
  notes?: IncidentNote[];
  created_at: string;
  updated_at: string;
}

export interface User {
  id: string;
  email: string;
  name: string;
  role: UserRole;
  team_id?: string;
  created_at: string;
}

// --- Metrics ---

export interface MetricsDataPoint {
  time: string;
  total_probes: number;
  success_count: number;
  availability_pct: number;
  avg_latency_ms: number;
  p95_latency_ms?: number;
  p99_latency_ms?: number;
  min_latency_ms?: number;
  max_latency_ms?: number;
}

export interface MetricsResult {
  service_id: string;
  from: string;
  to: string;
  granularity: Granularity;
  data_points: MetricsDataPoint[];
}

export interface UptimeResult {
  service_id: string;
  from: string;
  to: string;
  availability_pct: number;
  total_probes: number;
  success_count: number;
}

export interface LatencyResult {
  service_id: string;
  from: string;
  to: string;
  avg_latency_ms: number;
  p95_latency_ms: number;
  p99_latency_ms: number;
  min_latency_ms: number;
  max_latency_ms: number;
}

// --- Dashboard ---

export interface DashboardServiceStatus {
  service_id: string;
  status: string;
  latency_ms: number;
  last_check: string;
  consecutive_failures: number;
}

export interface DashboardOverview {
  from: string;
  to: string;
  total: number;
  up: number;
  down: number;
  unknown: number;
  services: DashboardServiceStatus[];
}

// --- API Response Wrappers ---

export interface ApiMeta {
  total: number;
  limit: number;
  offset: number;
}

export interface ApiResponse<T> {
  data: T;
  meta?: ApiMeta;
}

export interface ApiError {
  error: {
    code: number;
    message: string;
  };
}

// --- Auth ---

export interface TokenResponse {
  access_token: string;
  refresh_token: string;
  expires_in: number;
}

export interface LoginRequest {
  email: string;
  password: string;
}

export interface RegisterRequest {
  email: string;
  password: string;
  name: string;
}

// --- Create/Update Requests ---

export interface CreateServiceRequest {
  name: string;
  description?: string;
  probe_type: ProbeType;
  target_url: string;
  probe_interval: string;
  timeout: string;
  http_config?: HTTPConfig;
  group_name?: string;
  tags?: string[];
  team_id?: string;
}

export interface CreateAlertRuleRequest {
  name: string;
  rule_type: AlertRuleType;
  config: Record<string, unknown>;
  notify_channels?: NotifyChannel[];
  cooldown?: string;
  is_enabled?: boolean;
}

export interface UpdateAlertRuleRequest {
  name?: string;
  rule_type?: AlertRuleType;
  config?: Record<string, unknown>;
  notify_channels?: NotifyChannel[];
  cooldown?: string;
  is_enabled?: boolean;
}

export interface AddNoteRequest {
  author: string;
  content: string;
}

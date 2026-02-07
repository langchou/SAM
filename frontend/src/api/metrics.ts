import client from './client';
import type {
  ApiResponse,
  MetricsResult,
  UptimeResult,
  LatencyResult,
  DashboardOverview,
  Granularity,
} from './types';

export interface MetricsParams {
  from?: string;
  to?: string;
  granularity?: Granularity;
}

export async function getServiceMetrics(
  serviceId: string,
  params?: MetricsParams
): Promise<MetricsResult> {
  const res = await client.get<ApiResponse<MetricsResult>>(
    `/services/${serviceId}/metrics`,
    { params }
  );
  return res.data.data;
}

export async function getServiceUptime(
  serviceId: string,
  params?: { from?: string; to?: string }
): Promise<UptimeResult> {
  const res = await client.get<ApiResponse<UptimeResult>>(
    `/services/${serviceId}/uptime`,
    { params }
  );
  return res.data.data;
}

export async function getServiceLatency(
  serviceId: string,
  params?: { from?: string; to?: string }
): Promise<LatencyResult> {
  const res = await client.get<ApiResponse<LatencyResult>>(
    `/services/${serviceId}/latency`,
    { params }
  );
  return res.data.data;
}

export async function getDashboardOverview(
  params?: { from?: string; to?: string }
): Promise<DashboardOverview> {
  const res = await client.get<ApiResponse<DashboardOverview>>(
    '/dashboard/overview',
    { params }
  );
  return res.data.data;
}

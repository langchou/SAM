import client from './client';
import type {
  ApiResponse,
  AlertRule,
  CreateAlertRuleRequest,
  UpdateAlertRuleRequest,
} from './types';

export async function listAlertsByService(serviceId: string): Promise<AlertRule[]> {
  const res = await client.get<ApiResponse<AlertRule[]>>(
    `/services/${serviceId}/alerts`
  );
  return res.data.data;
}

export async function createAlertRule(
  serviceId: string,
  data: CreateAlertRuleRequest
): Promise<AlertRule> {
  const res = await client.post<ApiResponse<AlertRule>>(
    `/services/${serviceId}/alerts`,
    data
  );
  return res.data.data;
}

export async function getAlertRule(alertId: string): Promise<AlertRule> {
  const res = await client.get<ApiResponse<AlertRule>>(`/alerts/${alertId}`);
  return res.data.data;
}

export async function updateAlertRule(
  alertId: string,
  data: UpdateAlertRuleRequest
): Promise<AlertRule> {
  const res = await client.put<ApiResponse<AlertRule>>(`/alerts/${alertId}`, data);
  return res.data.data;
}

export async function deleteAlertRule(alertId: string): Promise<void> {
  await client.delete(`/alerts/${alertId}`);
}

import client from './client';
import type {
  ApiResponse,
  Service,
  CreateServiceRequest,
} from './types';

export interface ServiceListParams {
  limit?: number;
  offset?: number;
  status?: string;
  tags?: string;
  group?: string;
}

export async function listServices(params?: ServiceListParams): Promise<ApiResponse<Service[]>> {
  const res = await client.get<ApiResponse<Service[]>>('/services', { params });
  return res.data;
}

export async function getService(id: string): Promise<Service> {
  const res = await client.get<ApiResponse<Service>>(`/services/${id}`);
  return res.data.data;
}

export async function createService(data: CreateServiceRequest): Promise<Service> {
  const res = await client.post<ApiResponse<Service>>('/services', data);
  return res.data.data;
}

export async function updateService(
  id: string,
  data: Partial<CreateServiceRequest> & { is_active?: boolean }
): Promise<Service> {
  const res = await client.put<ApiResponse<Service>>(`/services/${id}`, data);
  return res.data.data;
}

export async function deleteService(id: string): Promise<void> {
  await client.delete(`/services/${id}`);
}

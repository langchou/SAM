import client from './client';
import type {
  ApiResponse,
  Incident,
  AddNoteRequest,
} from './types';

export interface IncidentListParams {
  status?: string;
  limit?: number;
  offset?: number;
}

export async function listIncidents(
  params?: IncidentListParams
): Promise<ApiResponse<Incident[]>> {
  const res = await client.get<ApiResponse<Incident[]>>('/incidents', { params });
  return res.data;
}

export async function getIncident(id: string): Promise<Incident> {
  const res = await client.get<ApiResponse<Incident>>(`/incidents/${id}`);
  return res.data.data;
}

export async function acknowledgeIncident(id: string): Promise<Incident> {
  const res = await client.post<ApiResponse<Incident>>(
    `/incidents/${id}/acknowledge`
  );
  return res.data.data;
}

export async function resolveIncident(id: string): Promise<Incident> {
  const res = await client.post<ApiResponse<Incident>>(
    `/incidents/${id}/resolve`
  );
  return res.data.data;
}

export async function addIncidentNote(
  id: string,
  data: AddNoteRequest
): Promise<Incident> {
  const res = await client.post<ApiResponse<Incident>>(
    `/incidents/${id}/notes`,
    data
  );
  return res.data.data;
}

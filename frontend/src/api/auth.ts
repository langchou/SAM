import client from './client';
import type { ApiResponse, LoginRequest, RegisterRequest, TokenResponse } from './types';

export async function login(data: LoginRequest): Promise<TokenResponse> {
  const res = await client.post<ApiResponse<TokenResponse>>('/auth/login', data);
  return res.data.data;
}

export async function register(data: RegisterRequest): Promise<TokenResponse> {
  const res = await client.post<ApiResponse<TokenResponse>>('/auth/register', data);
  return res.data.data;
}

export async function refreshToken(refreshToken: string): Promise<TokenResponse> {
  const res = await client.post<ApiResponse<TokenResponse>>('/auth/refresh', {
    refresh_token: refreshToken,
  });
  return res.data.data;
}

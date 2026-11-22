import { api } from '@/shared/api/client';
import type { UserInfo } from '@/shared/api/types';

export const register = (userName: string, password: string, code = '') =>
  api.post<UserInfo>('v1.auth/register', { user_name: userName, user_pwd: password, code });

export const sendSms = (purpose: 'register' | 'findpass', phone: string) =>
  api.get<string>(purpose === 'register' ? 'v1.auth/registerSms' : 'v1.auth/findpasssms', {
    to: phone,
    ac: 'phone',
  });

export const resetPassword = (phone: string, password: string, code: string) =>
  api.post<string>('v1.auth/findpass', { to: phone, user_pwd: password, code });

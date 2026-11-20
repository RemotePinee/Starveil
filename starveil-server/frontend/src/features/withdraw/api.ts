import { api } from '@/shared/api/client';
import type { GoldTip, WithdrawApply } from '@/shared/api/types';

export const fetchGoldTip = () => api.get<GoldTip>('v1.user/goldTip');

export type WithdrawInput = {
  amount: number;
  method: string;
  accountInfo: string;
  realname: string;
  qrcode: string;
};

export const applyWithdraw = (input: WithdrawInput) =>
  api.post<WithdrawApply>('v1.user/goldWithdrawApply', {
    amount: input.amount,
    method: input.method,
    account_info: input.accountInfo,
    realname: input.realname,
    qrcode: input.qrcode,
  });

export const uploadWithdrawQr = (file: File) =>
  api.upload<{ file: string }>('v1.upload/withdraw', file);

import { api } from '@/shared/api/client';
import type { OrderRow } from '@/shared/api/types';

export type OrderPage = { list: OrderRow[]; total: number };

export const fetchOrders = (page: number, limit: number) =>
  api.get<OrderPage>('v1.user/orderList', { page, limit });

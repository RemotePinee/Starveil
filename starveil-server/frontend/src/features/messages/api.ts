import { api } from '@/shared/api/client';
import type { MessagePage } from '@/shared/api/types';

export const fetchMessages = () => api.get<MessagePage>('v1.main/messages', { limit: 50 });
export const markMessagesRead = (ids: number[]) =>
  api.post<string>('v1.main/messageRead', { ids: ids.join(',') });

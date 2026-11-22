import { api } from '@/shared/api/client';
import type { MessagePage } from '@/shared/api/types';

export const fetchMessages = () => api.get<MessagePage>('v1.main/messages', { limit: 50 });
/** 顶栏铃铛只取未读数；后端 v1.main/push 的 count 就是同一份口径。 */
export const fetchPushCount = () => api.get<{ count: number }>('v1.main/push');
export const markMessagesRead = (ids: number[]) =>
  api.post<string>('v1.main/messageRead', { ids: ids.join(',') });

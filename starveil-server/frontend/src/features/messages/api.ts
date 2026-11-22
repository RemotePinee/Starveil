import { api } from '@/shared/api/client';
import type { MessagePage } from '@/shared/api/types';

export const fetchMessages = () => api.get<MessagePage>('v1.main/messages', { limit: 50 });
/** 实现放在 shared 层（站点头部要读，shared 不能依赖 features），这里保留同名导出。 */
export { fetchPushCount } from '@/shared/api/push';
export const markMessagesRead = (ids: number[]) =>
  api.post<string>('v1.main/messageRead', { ids: ids.join(',') });

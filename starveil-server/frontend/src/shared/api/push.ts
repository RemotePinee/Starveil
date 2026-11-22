import { api } from './client';

/**
 * 未读消息数。
 *
 * 站点头部的铃铛和「我的」页读的是同一份计数，所以放在 shared 层：
 * shared 不能反向依赖 features（`scripts/check-boundaries.mjs`）。
 */
export const fetchPushCount = () => api.get<{ count: number }>('v1.main/push');

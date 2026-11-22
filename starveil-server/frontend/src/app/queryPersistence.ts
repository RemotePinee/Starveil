/**
 * 会话快照的兼容入口。
 *
 * 真正的实现已经下沉到 `@/shared/lib/queryPersistence`：`shared/auth/AuthGate`
 * 与 `features/account/MePage` 都要在登出时清快照，而依赖方向规定
 * shared / feature 不能反向依赖 app（`scripts/check-boundaries.mjs`）。
 *
 * 这里保留 re-export，只为 `app/main.tsx` 这类应用层调用点不用改 import。
 */
export * from '@/shared/lib/queryPersistence';

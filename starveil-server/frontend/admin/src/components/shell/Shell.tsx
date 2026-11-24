import { Outlet } from '@tanstack/react-router';
import { FooterStrip } from './FooterStrip';
import { TopNav } from './TopNav';
import { TopProgress } from '@/components/ui/TopProgress';

/**
 * 应用外壳：顶栏 / 内容区 / 底部状态条三段。
 *
 * 外壳是路由表里的**布局路由**（见 router.tsx 的 `shellRoute`），不是根组件：
 * 登录页与它同级，因此这里不需要判断 pathname，也不会出现
 * "外壳已渲染、内容还是另一侧页面"的中间帧（那种帧表现为登录页被顶栏顶下去、
 * 或退出登录时整页往上跳）。
 */
export function Shell() {
  return (
    <div className="flex h-full min-h-0 flex-col gap-[var(--sf-space-3)] px-[var(--sf-space-5)] pt-[var(--sf-space-4)] pb-[var(--sf-space-2)]">
      {/* 全局请求进度条：挂一次，所有页面的 query 自动驱动，页面侧不用上报 */}
      <TopProgress />
      <TopNav />
      <Outlet />
      <FooterStrip />
    </div>
  );
}

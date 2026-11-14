import { Outlet } from '@tanstack/react-router';
import { FooterStrip } from './FooterStrip';
import { TopNav } from './TopNav';

/**
 * 应用外壳：`.app` 纵向三段——顶栏、bento 区（页面自己渲染）、底部状态条。
 *
 * 整屏不滚动，滚动发生在需要滚动的网格内部；这与拍板稿的布局一致，
 * 也让 1.55fr / 1fr 的行高比在任何屏高下都成立。
 */
export function Shell() {
  return (
    <div className="app">
      <TopNav />
      <Outlet />
      <FooterStrip />
    </div>
  );
}

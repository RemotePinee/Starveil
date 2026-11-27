/**
 * 路由切换期间的占位。
 *
 * 这里**不画任何东西**：全局顶部进度条（TopProgress）已经把 router 的导航中状态
 * 算进去了，页面里再来一条细线/骨架就是同一件事的第二个指示器，会看到两条一起动。
 *
 * 保留这个空盒子是为了布局：内容区在切换期间仍占满剩余高度，避免页头/页脚跳一下。
 */
export function RoutePending() {
  return <div className="min-h-0 flex-1" aria-busy="true" />;
}

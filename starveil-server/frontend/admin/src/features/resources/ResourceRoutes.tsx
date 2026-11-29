import { Link } from '@tanstack/react-router';
import { ResourcePage } from './ResourcePage';
import { VodCategoryAction } from './VodCategoryAction';

/*
 * 通用资源页的薄包装：一份 schema 覆盖多个列表，但路由级懒加载需要
 * 稳定的具名导出，不能把 <ResourcePage name=...> 写在 router 里（那会把
 * schema 与页面全打进首包）。
 */
export function ContentRoute() {
  return (
    <ResourcePage
      name="content"
      // 片库专属：换分类 + 查看来源（跳多源归并页）。schema 是纯数据，组件从路由这层注入。
      rowExtras={(row, afterChange) => (
        <>
          <VodCategoryAction key="cat" row={row} afterChange={afterChange} />
          <Link
            key="merge"
            to="/collect/merge"
            search={{ vod_id: Number(row.id), tab: 'same' }}
            className="btn btn-secondary btn-sm"
          >
            查看来源
          </Link>
        </>
      )}
    />
  );
}

export function TopicsRoute() {
  return <ResourcePage name="topics" />;
}

export function LiveRoute() {
  return <ResourcePage name="live" />;
}

export function OrdersRoute() {
  return <ResourcePage name="orders" />;
}

export function UsersRoute() {
  return <ResourcePage name="users" />;
}

export function CategoriesRoute() {
  return <ResourcePage name="categories" />;
}

export function PlayersRoute() {
  return <ResourcePage name="players" />;
}

export function PlansRoute() {
  return <ResourcePage name="plans" />;
}

export function DanmakuRoute() {
  return <ResourcePage name="danmaku" />;
}

export function CommentsRoute() {
  return <ResourcePage name="comments" />;
}

export function GbookRoute() {
  return <ResourcePage name="gbook" />;
}

export function LiveGroupsRoute() {
  return <ResourcePage name="livegroups" />;
}

export function SourcesRoute() {
  return <ResourcePage name="sources" />;
}

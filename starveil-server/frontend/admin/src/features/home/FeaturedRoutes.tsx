import { FeaturedPage } from './FeaturedPage';

/** 三个推荐位共用 FeaturedPage，只是 position 不同；拆成独立导出以便路由级懒加载。 */
export function FeaturedRoute() {
  return <FeaturedPage position="featured" />;
}

export function HotRoute() {
  return <FeaturedPage position="hot" />;
}

export function GuessRoute() {
  return <FeaturedPage position="guess" />;
}

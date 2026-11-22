/**
 * 首页模块的中文名。
 *
 * 单独一个文件是为了让 PhonePreview.tsx 与 preview-empty.tsx 都能引用，
 * 不至于为了一个常量互相 import 出环。
 */
export const MODULE_LABELS: Record<string, string> = {
  banner: '轮播',
  featured: '编辑精选',
  links: '快捷入口',
  blocks: '首页栏目',
  continue: '继续观看',
  topic: '专题',
  live: '直播',
  hot: '热度榜',
  guess: '猜你喜欢',
  trailer: '新片预告',
};

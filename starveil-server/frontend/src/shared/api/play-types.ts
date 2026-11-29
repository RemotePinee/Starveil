/**
 * 播放链路（v1.vod/playUrl、v1.shortPlay/unlock）的契约类型。
 *
 * 拆出来是因为 types.ts 已经超过 450 行闸门：
 * 把播放这一段（PlayInfo + PlayLine）独立成文件，业务/统计/会员等其它类型留在 types.ts。
 *
 * 后端契约：多源同剧归并 PR#9 加了 sid/from/lines[] 三个字段用于自动换源。
 */

/** 同一集在一条线路上的可选地址。
 *
 * status 语义：
 * - ready：可播，url 已签名可直接起播；
 * - broken：源站导入时标记为坏（不会用）；
 * - retired：线路已下线（不会用）；
 * - missing：该线路下没有这一集（不会用）。
 *
 * current=true 表示这是当前正在播放的那条；切换时跳过它。
 */
export type PlayLine = {
  sid: number;
  from: string;
  url: string;
  status: 'ready' | 'broken' | 'retired' | 'missing';
  current: boolean;
};

/**
 * `v1.vod/playUrl` 与 `v1.shortPlay/unlock` 的返回。
 *
 * `try_see_seconds` 是本次签名地址的有效时长：到点 CDN 直接 403，
 * 所以到点要重新拉一次地址，不要把它判成"播放失败"。
 */
export type PlayInfo = {
  url: string;
  episode_index: number;
  locked: boolean;
  try_see_seconds: number;
  points_price: number;
  points_balance: number;
  unlocked: boolean;
  /** 实际命中的线路 id：后端请求时回退可能换 sid，前端以此为准 */
  sid?: number;
  /** 实际命中的线路标识（from_code） */
  from?: string;
  /** 同一集在所有线路上的可选地址，运行期播放器失败时按序自动换源 */
  lines?: PlayLine[];
};

/** 后端统一响应壳；code !== 200 由 client 抛 ApiError。 */
export type Envelope<T> = {
  code: number;
  msg: string;
  data: T;
};

export type Site = {
  name: string;
  url: string;
  logo: string;
  icp: string;
  keywords: string;
  description: string;
  app_download_android_url?: string;
  app_download_ios_url?: string;
};

export type ShortPlayType = { type_id: number; type_name: string };

/** 后台广告位：status=1 且至少有一份素材时 Web 才展示。 */
export type AdSlot = {
  status: number;
  description: string;
  image: string;
  url: string;
  title: string;
  subtitle: string;
  seconds: number;
  interval: number;
};

export type Ads = {
  sdk_startup?: AdSlot | null;
  sdk_banner?: AdSlot | null;
  sdk_informationflow?: AdSlot | null;
  player_pause?: AdSlot | null;
  sdk_excitation?: AdSlot | null;
  ad_platform?: string;
  ad_consent_text?: string;
  ad_reward_video?: string;
  tradplus?: Record<string, string>;
};

export type DetailSections = {
  recommend: number;
  score: number;
  comment: number;
};

export type Startup = {
  name: string;
  home_modules: string[];
  search_hot: string[];
  member_enabled: string;
  force_login: string;
  /** 后台「皮肤（1-5）」；空/未知走默认青。 */
  app_theme_ui?: string;
  /** 后台「进详情/播放页自动播放」："1" 开启 / "0" 关闭；缺省按开启。仅 Web 与 Android 生效；iOS 详情页与播放器分离，进入详情不自动播放。 */
  app_detail_autoplay?: string;
  login_modes?: string[];
  register_modes?: string[];
  login_default?: string;
  agreement_url?: string;
  privacy_url?: string;
  agreement_content?: string;
  privacy_content?: string;
  detail_sections?: DetailSections;
  ads?: Ads | null;
  shortplay_type_id: number;
  /** 过滤分类 id 列表：这些分类的片子不进片库列表/搜索/筛选，只能按分类直接取。 */
  filter_type_ids?: number[];
  shortplay_types: ShortPlayType[];
  shortplay_tabs: ShortPlayType[];
  /** 两级分类树；旧后端没有这个字段，缺省按空处理。 */
  shortplay_categories?: ShortPlayCategory[];
};

export type ShortPlayCategory = {
  id: number;
  name: string;
  children?: ShortPlayCategory[];
};

export type Banner = {
  id: number;
  title: string;
  subtitle: string;
  pic: string;
  vod_id: number;
  url: string;
  style: string;
};

export type HomeLink = {
  title: string;
  subtitle: string;
  bg: string;
  target_type: string;
  target_id: number;
  url: string;
};

export type VodItem = {
  vod_id: number;
  vod_name: string;
  vod_pic: string;
  /** 横版海报（vod_pic_slide）。空串表示源站没给，用 vod_pic 降级。 */
  vod_pic_slide?: string;
  vod_remarks: string;
  vod_year: string;
  vod_area: string;
  vod_score: string;
  vod_hits: number;
  vod_blurb: string;
  type_id: number;
  type_name: string;
  type_parent_name: string;
};

export type HomeBlock = {
  id: number;
  title: string;
  subtitle: string;
  layout: string;
  vods: VodItem[];
};

export type Spotlight = {
  title: string;
  subtitle: string;
  vods: VodItem[];
};

export type Page<T> = {
  total: number;
  page: number;
  limit: number;
  list: T[];
};

export type RankGroup = {
  vod_type_id: number;
  vod_type_name: string;
  vod_type_img: string;
  vod_list: VodItem[];
};

export type RankCatalog = {
  zhui: RankGroup[];
  list: RankGroup[];
};

/**
 * `v1.vod/playUrl` 与 `v1.shortPlay/unlock` 的返回：已拆到 ./play-types.ts（PlayInfo + PlayLine）。
 * 这里只 re-export，调用方不用改 import。
 */
export type { PlayInfo, PlayLine } from './play-types';

/** `v1.user/checkVodTrySee`；能力位 null 表示服务端没说，不是 0。 */
export type TrySee = {
  code: number;
  msg: string;
  trysee_seconds: number;
  status: number;
  member_enabled: number | null;
  can_vip: number | null;
  can_points: number | null;
  can_ad: number | null;
  points_price: number;
};

/** `GET v1.vod/videoProgress`：上次看到哪一集、第几秒。 */
export type WatchProgress = {
  vod_id: number;
  vod_name: string;
  vod_pic: string;
  type_name: string;
  vod_class: string;
  source_index: number;
  episode_index: number;
  progress_sec: number;
  updated_at: number;
};

/** 一条弹幕；`danmaku_time` 是秒（可带小数），`pending` 只有作者本人看得到。 */
export type Danmu = {
  danmaku_id: number;
  danmaku_time: number;
  danmaku_type: number;
  danmaku_color: string;
  danmaku_text: string;
  user_name: string;
  danmaku_send_time: number;
  pending: boolean;
};

export type CommentItem = {
  comment_id: number;
  content: string;
  user_nick_name: string;
  user_portrait: string;
  created_at: number;
  reply_to?: number;
  reply_to_name?: string;
  reply_to_content?: string;
  up_count?: number;
  down_count?: number;
  my_vote?: number;
};

export type CommentVoteResult = {
  comment_id: number;
  up_count: number;
  down_count: number;
  my_vote: number;
};

export type VodType = {
  type_id: number;
  type_name: string;
  type_pid: number;
  extend: {
    area: string[];
    year: string[];
    class: string[];
    lang: string[];
  } | null;
};

export type UserGroup = {
  group_id: number;
  group_name: string;
  group_status: number;
  group_type: string;
  group_points_day: number;
  group_points_week: number;
  group_points_month: number;
  group_points_year: number;
  group_points_free: number;
};

export type UserInfo = {
  user_id: number;
  user_name: string;
  user_nick_name: string;
  user_portrait: string;
  user_portrait_thumb: string;
  group_id: number;
  user_level: string;
  points: number;
  user_points: number;
  user_points_froze: number;
  user_gold: string;
  view_seconds: number;
  is_vip: boolean;
  user_status: number;
  user_end_time: number;
  user_view_count: string;
  is_agents: string;
  group: UserGroup | null;
};

export type Favorite = {
  vod_id: number;
  title: string;
  poster: string;
  created_at: number;
};

export type Progress = {
  vod_id: number;
  vod_name: string;
  vod_pic: string;
  type_name: string;
  vod_class: string;
  source_index: number;
  episode_index: number;
  progress_sec: number;
  updated_at: number;
};

export type MemberPlan = {
  plan_id: number;
  title: string;
  period: string;
  days: number;
  price_yuan: number;
  points_price: number;
};

export type MemberGroup = {
  group_id: number;
  group_name: string;
  group_status: number;
  group_points_day: number;
  group_points_week: number;
  group_points_month: number;
  group_points_year: number;
  plans: MemberPlan[] | null;
};

export type MemberGroupCatalog = {
  list: Record<string, MemberGroup>;
};

export type PayChannel = {
  code: string;
  name: string;
  icon: string;
};

export type OrderCreate = {
  user_id: number;
  order_code: string;
  order_price: string;
  order_time: number;
  order_points: number;
};

export type OrderStatus = {
  order_id: number;
  user_id: number;
  order_status: number;
  order_code: string;
  order_price: string;
  order_time: number;
  order_points: number;
  order_pay_type: string;
  order_pay_time: number;
  order_remarks: string;
};

export type OrderRow = {
  id: number;
  order_no: string;
  account_id: number;
  amount: number;
  payment: string;
  status: string;
  plan: string;
  plan_id: number;
  days: number;
  group_id: number;
  created_at: string;
};

export type BuyCardResult = {
  msg: string;
  card_type: string;
  card_value: number;
  group_id: number;
  membership_end: number;
};

export type Topic = {
  topic_id: string;
  topic_name: string;
  topic_pic: string;
  topic_blurb: string;
  topic_content: string;
};

export type TopicDetail = Topic & {
  topic_tag: string;
  vod_list: VodItem[];
};

export type LiveGroup = {
  group: string;
  count: number;
};

export type LiveChannel = {
  id: number;
  name: string;
  img: string;
  url: string;
  group: string;
};

export type LivePage = {
  total: number;
  page: number;
  limit: number;
  groups: LiveGroup[];
  list: LiveChannel[];
};

export type Message = {
  id: number;
  kind: string;
  template: string;
  title: string;
  content: string;
  cover: string;
  icon: string;
  badge: string;
  cta: string;
  action_type: string;
  action_value: string;
  created_at: number;
  read: boolean;
  force: boolean;
};

export type MessagePage = {
  list: Message[];
  total: number;
  unread: number;
};

export type GoldTip = {
  msg: string;
  info: string;
};

export type WithdrawApply = {
  info: string;
};

export type PlayURL = {
  nid: number;
  name: string;
  url: string;
  locked?: boolean;
};

export type PlaySource = {
  sid: number;
  from: string;
  show: string;
  need_parse: number;
  has_player: boolean;
  parse_url: string;
  parse_json_url?: string;
  tip: string;
  url_count: number;
  urls: PlayURL[];
  player_info?: { hongguo?: string; hongguo_match?: string; play_locked?: string };
};

export type VodDetail = VodItem & {
  /** 关联轮播/幻灯片图（banner.pic）；空时回退到 vod_pic。 */
  vod_pic_banner?: string;
  vod_play_list: PlaySource[];
  vod_related?: VodItem[];
};

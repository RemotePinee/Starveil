/**
 * 资源页的配置类型。
 *
 * 单独一个文件是因为 schema.ts 只负责登记资源，类型被页面、工具函数、
 * 表单控件三处共用——放在 schema.ts 里会让那份登记表越长越难读。
 */

export type FieldType = 'text' | 'number' | 'select' | 'textarea' | 'switch' | 'image';

export type Field = {
  key: string;
  label: string;
  type?: FieldType;
  /** 字段说明：非空时标签后面挂一个 `!` 图标，悬浮显示。 */
  /**
   * switch 字段提交给后端的形态，默认 `int`（1/0）。
   *
   * 必须显式区分：Go 侧既有 int 列（`vodplayer.need_parse`）也有 bool 字段
   * （会员组的 `is_default` / `ad_free`）。表单控件里开关一律是布尔，
   * 提交时不按后端类型还原就是 400「请求体不是合法 JSON」——
   * 播放器页那条"关了解析保存不了"就是这么来的。
   */
  switchAs?: 'int' | 'bool';
  /**
   * 选项值允许数字（弹幕状态 0 / 1）：控件层按字符串渲染，
   * 回写时再还原成原来的类型，提交给后端的就是数字。
   */
  options?: { value: string | number; label: string }[];
  /**
   * 字段下方的说明文案。
   *
   * 后台有不少「填什么、后面发生什么」不直观的字段（会员组 id、售价单位、
   * 权限开关），没有提示时运营只能靠猜，猜错的结果就是配了没反应。
   */
  hint?: string;
  /**
   * 分组标题。
   *
   * 连续的、section 相同的字段会被收进同一个带标题的区块；不填就平铺。
   * 用于把「权限」这类会持续增加的一批开关和普通字段分开，
   * 加新权限时只要在 schema 里插一行、带上同一个 section 即可。
   */
  section?: string;
};

/** 徽章色调：待审用警示色、通过用强调色、拒绝走中性色。 */
export type BadgeTone = 'warn' | 'ok' | 'neutral';

/**
 * 状态值 → 中文标签 + 色调。
 *
 * 键按 String(value) 存：弹幕的 0 / 1 是数字，评论的 status 是字符串，
 * 同一张映射表要能同时命中两种。
 */
export type StatusBadgeMap = Record<string, { label: string; tone: BadgeTone }>;

/** 状态筛选的一档：value 留空表示「全部」，请求里就不带这个参数。 */
export type StatusFilterOption = { value: string | number; label: string };

/**
 * 表格上方的状态筛选（审核三件套）。
 *
 * 默认档只写在 defaultValue 一处：defaultFilter 由它派生，页面初值也读它。
 * 默认值若在这里和页面各写一份，改一处漏一处就会出现"默认还在看旧状态"。
 */
export type StatusFilter = {
  /** 查询参数名，目前只有 status */
  key: string;
  /** 控件可访问名（读屏念「状态筛选」） */
  label: string;
  options: StatusFilterOption[];
  /** 默认档：取 options 里某一档的 value，必须能在 options 中命中 */
  defaultValue: string | number;
};

export type ColumnSpec = {
  key: string;
  label: string;
  /** 配置后这一列渲染徽章而不是英文原值（状态列专用） */
  badge?: StatusBadgeMap;
  /**
   * 列宽（Tailwind 宽类，白名单见 DataTable 的 WIDTH_PX）。
   *
   * 不填的列平分剩余宽度。播放器页曾经把两个长 URL 摊成两列，
   * 结果表头挤成一团、状态离操作十万八千里——列少而窄比列多而等分更好读。
   */
  width?: string;
  /**
   * 自定义单元格渲染（返回 null 时回落到默认格式化）。
   *
   * 与 [ColumnSpec.badge] 二选一：badge 是"原值 → 中文"的简单映射，
   * 需要多个字段合成一个徽章（播放器页的解析方式）时才用 render。
   */
  render?: (row: Record<string, unknown>) => React.ReactNode;
};

/**
 * 审核类资源的批量动作。
 *
 * 行内动作和批量动作共用同一份配置：两边都用同一个 /status 接口，
 * 只是 body 换成 {ids,status}。文案、状态值各写一份迟早会对不上。
 */
export type ReviewConfig = {
  /** 审核接口（相对 /admin/api/），如 comments/status */
  path: string;
  /** 通过侧：写回的状态值 + 按钮文案（弹幕是「显示」） */
  approve: { status: string | number; label: string };
  /** 拒绝侧：写回的状态值 + 按钮文案（弹幕是「屏蔽」） */
  reject: { status: string | number; label: string };
  /** 确认文案里的量词：3 条评论 / 3 条留言 / 3 条弹幕 */
  noun: string;
};

export type RowAction = {
  label: string;
  path: string;
  body: (row: Record<string, unknown>) => Record<string, unknown> | Promise<Record<string, unknown>>;
  when?: (row: Record<string, unknown>) => boolean;
  /** 需要二次确认时的提示文案 */
  confirm?: string;
  /** 破坏性动作（硬删除）：按钮用警示色，和普通操作区分开 */
  danger?: boolean;
};

export type ResourceConfig = {
  /** 左侧导航标题 */
  title: string;
  /** 页面级补充说明（例如端侧生效范围），非空时在标题旁挂信息图标 Tooltip */
  hint?: string;
  /** 后台接口路径（相对 /admin/api/） */
  endpoint: string;
  /** 主键字段名 */
  idKey: string;
  /** 是否只读（订单/用户这类不给新增） */
  readonly?: boolean;
  /** 表格里显示的列 */
  columns: ColumnSpec[];
  /** 编辑表单字段 */
  fields: Field[];
  /**
   * 列表是否支持后端分页（page/limit + 响应带 total）。默认 false。
   *
   * 后端 page 从 1 开始，total 是筛选后的真实总数（不是本页条数），
   * 页面按 total 算页数。标 false 的接口只认 limit，页面就不画翻页，
   * 免得运营翻到第 2 页发现还是同一批数据。
   */
  paged?: boolean;
  /** 列表是否支持关键字搜索（wd）。默认与 paged 相同。 */
  search?: boolean;
  /** 单次请求条数：分页资源是每页条数，不分页资源取后端允许的上限。 */
  limit?: number;
  /** 直接下载的 CSV 地址（相对 /admin/api/） */
  exportPath?: string;
  /** 详情接口（GET，带 ?id=），配置后行内出现「详情」 */
  detailPath?: string;
  /**
   * 层级字段名（如 parent_id）。配置后列表按父子顺序排列，
   * 子项缩进并在前面显示 └，父级列显示父级名称而不是 id。
   */
  treeKey?: string;
  /**
   * 状态筛选下拉（表格上方，与搜索/导出同一行）。
   *
   * 配置后页面画一个 Select，当前档位随请求带走——审核队列靠它
   * 在「待审 / 已通过 / 已拒绝 / 全部」之间切换，误拒的历史行才改得回来。
   */
  filter?: StatusFilter;
  /**
   * 进页面就生效的筛选条件，每次取列表都带上。
   *
   * 审核队列靠它直接落在待办页：`{status: 'pending'}` / 弹幕 `{status: 0}`，
   * 运营打开页面第一眼就是待审的那批，而不是混着已通过的历史数据。
   * 有 filter 的资源由 `filter.defaultValue` 派生，不在这里另写默认值。
   */
  defaultFilter?: Record<string, string | number>;
  /**
   * 行内动作按钮（如订单的「标记已支付」「关闭订单」）。
   *
   * path 是相对 /admin/api/ 的 POST 地址；body 由当前行生成，
   * 需要补查详情时允许返回 Promise；when 不满足时按钮不出现。
   */
  rowActions?: RowAction[];
  /**
   * 审核配置：配置后表格出现选择列与批量操作条，
   * 行内动作也从这里生成（见 schema/review.ts）。
   */
  review?: ReviewConfig;
  /**
   * 批量删除：配置后表格出现选择列，批量操作条多一个「批量删除」。
   *
   * 用于必须真正删库的资源（弹幕刷屏、片库硬删）。删除不可恢复，
   * path 收 `{ids:[...]}` 并返回 `{applied:N}`；页面一律二次确认。
   * noun 是确认文案里的量词（默认「记录」）。
   */
  batchDelete?: { path: string; noun?: string };
};

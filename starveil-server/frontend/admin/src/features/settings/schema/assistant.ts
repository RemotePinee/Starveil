/**
 * AI 助手设置组：从 schema.ts 拆出（原文件超 450 行闸门）。
 *
 * 额度三档（guest/user/member）全部后台可改，不写死。
 * 模型只做意图解析，回答由服务端模板拼；rerank 默认关。
 * 模型密钥不在这里：只写不读，走服务端 .env，设置页不提供编辑入口。
 */
import type { SettingGroup } from '../schema';

const SWITCH = 'switch' as const;

export const ASSISTANT_GROUP: SettingGroup = {
  /*
   * AI 助手：额度三档（guest/user/member）全部后台可改，不写死。
   * 模型只做意图解析，回答由服务端模板拼；rerank 默认关。
   * 密钥（base_url/model/api_key）不在设置页，只走 .env。
   */
  title: 'AI 助手',
  note: '额度按用户消息计，超限降级为关键词搜索不报错；后台助手不限次但单独计成本。',
  fields: [
    {
      key: 'assistant.quota.guest.ip_daily',
      label: '未登录 · 每 IP 每日次数',
      type: 'number',
      section: 'C 端额度',
      hint: '未登录按单轮关键词搜索；耗尽后提示',
    },
    {
      key: 'assistant.quota.user.account_daily',
      label: '登录非会员 · 每账号每日次数',
      type: 'number',
      section: 'C 端额度',
      hint: '与 IP 额度取更严',
    },
    {
      key: 'assistant.quota.user.ip_daily',
      label: '登录非会员 · 每 IP 每日次数',
      type: 'number',
      section: 'C 端额度',
      hint: '与账号额度取更严',
    },
    {
      key: 'assistant.quota.member.account_daily',
      label: '会员 · 每账号每日次数',
      type: 'number',
      section: 'C 端额度',
      hint: '默认继承登录非会员，可单独调高',
    },
    {
      key: 'assistant.quota.member.ip_daily',
      label: '会员 · 每 IP 每日次数',
      type: 'number',
      section: 'C 端额度',
      hint: '与账号额度取更严',
    },
    {
      key: 'assistant.quota.window_hours',
      label: '额度窗口（小时）',
      type: 'number',
      section: 'C 端额度',
      hint: '默认 24；滑动窗口，不用固定窗口',
    },
    {
      key: 'assistant.session.turns',
      label: '单会话保留轮数',
      type: 'number',
      section: '会话与超时',
      hint: '默认 20 轮，超出丢最旧',
    },
    {
      key: 'assistant.response_timeout_ms',
      label: '单次响应超时（毫秒）',
      type: 'number',
      section: '会话与超时',
      hint: '默认 15000；超时降级关键词搜索',
    },
    {
      key: 'assistant.rerank.enabled',
      label: '相似推荐重排',
      type: SWITCH,
      section: '相似推荐',
      hint: '默认关；开启后模型只对候选 ≤N 条打分排序，不生成结果集',
    },
    {
      key: 'assistant.rerank.max_candidates',
      label: '重排候选上限',
      type: 'number',
      section: '相似推荐',
      hint: '默认 8；只给片名+分类+简介前 80 字',
    },
    {
      key: 'assistant.max_cards',
      label: '单轮最多推荐影片数',
      type: 'number',
      section: '选片策略',
      hint: '默认 6；影响 C 端单次回答返回的片卡上限',
    },
    {
      key: 'assistant.allow_unlisted',
      label: '片库未收录时允许大模型推荐',
      type: SWITCH,
      section: '选片策略',
      hint: '开启后片库搜不到时会输出真实作品推荐与「求片收录」卡片，并沉淀求片榜单',
    },
    {
      key: 'assistant.web_shortplay_filter',
      label: 'Web 端默认过滤短剧结果',
      type: SWITCH,
      section: '选片策略',
      hint: '严格按「设置 → 基础 → 短剧分类 id（shortplay_type_id）」判定短剧（请先确保已配好该项）；关：保留并标「仅限 App 观看」；开：Web 端直接过滤短剧。只影响 Web 端，Android 与 iOS 原生端照常可播短剧',
    },
    {
      key: 'assistant.admin.model_enabled',
      label: '后台助手调用模型',
      type: SWITCH,
      section: '后台',
      hint: '关掉退化为本地知识库检索；开启后可在 Agent 诊断与知识库模式间切换',
    },
    {
      key: 'assistant.llm.base_url',
      label: '模型接口地址',
      section: '模型接入',
      placeholder: 'https://api.example.com/v1',
      hint: '必须 https；服务端会拒绝内网、环回与 169.254 地址',
    },
    {
      key: 'assistant.llm.model',
      label: '模型名',
      section: '模型接入',
      placeholder: 'gpt-4o-mini',
      hint: '供应商侧的模型标识',
    },
    {
      key: 'assistant.web_search.enabled',
      label: '启用联网搜索',
      type: SWITCH,
      section: '联网搜索',
      hint: '关闭或未配置时保持纯站内检索；开启后 C 端选片 Agent 可联网查豆瓣高分与新片口碑并自动对比站内收录',
    },
    {
      key: 'assistant.web_search.provider',
      label: '搜索引擎',
      type: 'select',
      section: '联网搜索',
      options: [
        { value: '', label: '未选择' },
        { value: 'bocha', label: '博查 Bocha（推荐中文/豆瓣）' },
        { value: 'tavily', label: 'Tavily' },
        { value: 'serper', label: 'Serper（Google）' },
        { value: 'searxng', label: '自建 SearXNG' },
      ],
      hint: '博查/Tavily/Serper 需配置下方 API Key；自建 SearXNG 需填写下方接口地址',
    },
    {
      key: 'assistant.web_search.base_url',
      label: '搜索接口地址（可选）',
      section: '联网搜索',
      placeholder: 'https://search.example.com',
      hint: 'SearXNG 必填；其他引擎留空使用官方地址。必须 https，服务端拒绝内网与环回地址',
    },
    {
      key: 'assistant.event.origins',
      label: 'C 端域名白名单',
      type: 'textarea',
      rows: 2,
      section: '埋点',
      placeholder: 'https://vs.mnuk.cn',
      hint: '每行一个；Origin 为空的请求（原生客户端）直接放行',
    },
  ],
};

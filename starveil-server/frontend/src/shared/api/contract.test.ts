import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { describe, expect, it } from 'vitest';
import type {
  Banner,
  BuyCardResult,
  CommentItem,
  CommentVoteResult,
  Danmu,
  Favorite,
  HomeBlock,
  LivePage,
  MemberGroupCatalog,
  Page,
  Startup,
  Topic,
  TrySee,
  UserInfo,
  VodDetail,
  VodType,
} from './types';

/**
 * Go → Web 契约快照测试。
 *
 * 直接读取 Go 侧 `internal/transport/dto/testdata/contract/*.json`（唯一真源），
 * 与 Kotlin 侧 `ContractSnapshotTest` 形成三端闭环：Go DTO 改字段名、类型或可空性时，
 * Web 前端单测立刻报错，而不依赖运行期发请求才暴露。
 */
const CONTRACT_DIR = resolve(process.cwd(), '../internal/transport/dto/testdata/contract');

function loadDomain(name: string): Record<string, unknown> {
  const raw = readFileSync(resolve(CONTRACT_DIR, `${name}.json`), 'utf8');
  return JSON.parse(raw) as Record<string, unknown>;
}

describe('Go 契约快照与 Web 类型对齐', () => {
  it('v1.main: banner / category / startup 字段结构匹配', () => {
    const main = loadDomain('v1.main');
    const banners = (main.banner as { list: Banner[] }).list;
    expect(banners.length).toBeGreaterThan(0);
    expect(typeof banners[0]?.vod_id).toBe('number');
    expect(typeof banners[0]?.pic).toBe('string');

    const blocks = (main.category as { list: HomeBlock[] }).list;
    expect(blocks.length).toBeGreaterThan(0);
    expect(Array.isArray(blocks[0]?.vods)).toBe(true);
    expect(typeof blocks[0]?.vods[0]?.vod_id).toBe('number');

    const startup = main.startup as Startup;
    expect(typeof startup.name).toBe('string');
    expect(Array.isArray(startup.home_modules)).toBe(true);
    expect(Array.isArray(startup.search_hot)).toBe(true);
    expect(typeof startup.shortplay_type_id).toBe('number');
  });

  it('v1.vod: detail 与 types 匹配 VodDetail / VodType', () => {
    const vod = loadDomain('v1.vod');
    const detail = vod.detail as VodDetail;
    expect(typeof detail.vod_id).toBe('number');
    expect(typeof detail.vod_name).toBe('string');
    expect(Array.isArray(detail.vod_play_list)).toBe(true);
    expect(typeof detail.vod_play_list[0]?.sid).toBe('number');
    expect(Array.isArray(detail.vod_play_list[0]?.urls)).toBe(true);

    const types = (vod.types as { list: VodType[] }).list;
    expect(types.length).toBeGreaterThan(0);
    expect(typeof types[0]?.type_id).toBe('number');
    expect(typeof types[0]?.type_name).toBe('string');
  });

  it('v1.user: detail / checkVodTrySee / favs / buy / groups（含 plans: null 边界）', () => {
    const user = loadDomain('v1.user');
    const info = user.detail as UserInfo;
    expect(typeof info.user_id).toBe('number');
    expect(typeof info.is_vip).toBe('boolean');
    expect(typeof info.points).toBe('number');

    const trySee = user.checkVodTrySee as TrySee;
    expect(typeof trySee.trysee_seconds).toBe('number');
    expect(trySee.can_ad === null || typeof trySee.can_ad === 'number').toBe(true);

    const favs = user.favs as Page<Favorite>;
    expect(Array.isArray(favs.list)).toBe(true);
    expect(typeof favs.list[0]?.vod_id).toBe('number');

    const buy = user.buy as BuyCardResult;
    expect(typeof buy.card_value).toBe('number');
    expect(typeof buy.membership_end).toBe('number');

    const groups = user.groups as MemberGroupCatalog;
    // Go 侧空切片会序列化成 null：显式校验 plans 可为数组或 null
    for (const group of Object.values(groups.list)) {
      expect(typeof group.group_id).toBe('number');
      expect(group.plans === null || Array.isArray(group.plans)).toBe(true);
    }
  });

  it('v1.comment & v1.danmu: 列表与投票结构对齐', () => {
    const comment = loadDomain('v1.comment');
    const page = comment.get as Page<CommentItem>;
    expect(page.list.length).toBeGreaterThan(0);
    expect(typeof page.list[0]?.comment_id).toBe('number');
    expect(typeof page.list[0]?.content).toBe('string');

    const vote = comment.vote as CommentVoteResult;
    expect(typeof vote.comment_id).toBe('number');
    expect(typeof vote.my_vote).toBe('number');

    const danmu = loadDomain('v1.danmu');
    const danmus = (danmu.list as { total: number; list: Danmu[] }).list;
    expect(danmus.length).toBeGreaterThan(0);
    expect(typeof danmus[0]?.danmaku_time).toBe('number');
    expect(typeof danmus[0]?.pending).toBe('boolean');
  });

  it('v1.topic & v1.zhibo: 专题与直播结构对齐', () => {
    const topic = loadDomain('v1.topic');
    const topics = (topic.topicList as Page<Topic>).list;
    expect(topics.length).toBeGreaterThan(0);
    expect(typeof topics[0]?.topic_id).toBe('string');

    const zhibo = loadDomain('v1.zhibo');
    const live = zhibo.zhibo as LivePage;
    expect(Array.isArray(live.groups)).toBe(true);
    expect(Array.isArray(live.list)).toBe(true);
    expect(typeof live.list[0]?.id).toBe('number');
  });
});

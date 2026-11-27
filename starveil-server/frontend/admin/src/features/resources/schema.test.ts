import { describe, expect, it } from 'vitest';
import { RESOURCES } from './schema';

describe('RESOURCES 行内动作', () => {
  it('片库：在架可下架，已下线可上架', () => {
    const acts = RESOURCES.content?.rowActions ?? [];
    const offline = acts.find((a) => a.label === '下架');
    const online = acts.find((a) => a.label === '上架');
    expect(offline?.when?.({ status: 'published' })).toBe(true);
    expect(offline?.when?.({ status: 'offline' })).toBe(false);
    expect(online?.when?.({ status: 'offline' })).toBe(true);
    expect(online?.when?.({ status: 'published' })).toBe(false);
    expect(offline?.path).toBe('vods/update');
  });

  it('订单：只有待支付才有「标记已支付 / 关闭」两个动作', () => {
    const acts = RESOURCES.orders?.rowActions ?? [];
    expect(acts.filter((a) => a.when?.({ status: 'pending' }))).toHaveLength(2);
    expect(acts.filter((a) => a.when?.({ status: 'paid' }))).toHaveLength(0);
  });
});

describe('审核队列的分页能力', () => {
  it('评论 / 留言 / 弹幕支持翻页，但不支持关键字（后端没有 wd）', () => {
    for (const key of ['comments', 'gbook', 'danmaku']) {
      const cfg = RESOURCES[key];
      expect(cfg?.paged).toBe(true);
      expect(cfg?.search).toBe(false);
      // 每页条数要落在 service 层 reviewPage 的上限内，否则会被重置成默认值
      expect(cfg?.limit ?? 0).toBeGreaterThan(0);
      expect(cfg?.limit ?? 0).toBeLessThanOrEqual(100);
    }
  });

  it('订单支持翻页但不支持关键字（后端没有 wd 参数）', () => {
    expect(RESOURCES.orders?.paged).toBe(true);
    expect(RESOURCES.orders?.search).toBe(false);
  });
});

describe('审核队列的默认筛选与状态徽章', () => {
  it('进页面只看待审：评论 / 留言 pending，弹幕 0', () => {
    expect(RESOURCES.comments?.defaultFilter).toEqual({ status: 'pending' });
    expect(RESOURCES.gbook?.defaultFilter).toEqual({ status: 'pending' });
    expect(RESOURCES.danmaku?.defaultFilter).toEqual({ status: 0 });
  });

  it('状态列按中文映射出徽章，不再直接摊英文原值', () => {
    const status = RESOURCES.comments?.columns.find((c) => c.key === 'status');
    expect(status?.badge?.pending?.label).toBe('待审');
    expect(status?.badge?.published?.label).toBe('已通过');
    expect(status?.badge?.rejected?.label).toBe('已拒绝');
    const dm = RESOURCES.danmaku?.columns.find((c) => c.key === 'status');
    expect(dm?.badge?.['0']?.label).toBe('待审');
    expect(dm?.badge?.['1']?.label).toBe('已通过');
    expect(dm?.badge?.['2']?.label).toBe('已拒绝');
  });
});

describe('审核行内动作', () => {
  it('评论：待审可「通过 / 拒绝」，已通过的只剩「拒绝」，只有拒绝要确认', () => {
    const acts = RESOURCES.comments?.rowActions ?? [];
    const pass = acts.find((a) => a.label === '通过');
    const deny = acts.find((a) => a.label === '拒绝');
    expect(pass?.when?.({ status: 'pending' })).toBe(true);
    expect(pass?.when?.({ status: 'published' })).toBe(false);
    expect(deny?.when?.({ status: 'pending' })).toBe(true);
    expect(deny?.when?.({ status: 'rejected' })).toBe(false);
    expect(pass?.confirm).toBeUndefined();
    expect(deny?.confirm).toBeTruthy();
    expect(pass?.body({ id: 7 })).toEqual({ id: 7, status: 'published' });
    expect(deny?.body({ id: 7 })).toEqual({ id: 7, status: 'rejected' });
  });

  it('弹幕：待审可「通过」，已通过可「拒绝」，状态写回数字', () => {
    const acts = RESOURCES.danmaku?.rowActions ?? [];
    const pass = acts.find((a) => a.label === '通过');
    const deny = acts.find((a) => a.label === '拒绝');
    expect(pass?.when?.({ status: 0 })).toBe(true);
    expect(pass?.when?.({ status: 1 })).toBe(false);
    expect(deny?.when?.({ status: 1 })).toBe(true);
    expect(pass?.body({ id: 3 })).toEqual({ id: 3, status: 1 });
    expect(deny?.body({ id: 3 })).toEqual({ id: 3, status: 2 });
  });

  it('批量审核的路径与文案与后端契约一致', () => {
    expect(RESOURCES.comments?.review).toMatchObject({ path: 'comments/status', noun: '评论' });
    expect(RESOURCES.gbook?.review?.path).toBe('gbook/status');
    expect(RESOURCES.danmaku?.review).toMatchObject({ path: 'danmaku/status', noun: '弹幕' });
    expect(RESOURCES.danmaku?.review?.approve.label).toBe('通过');
    expect(RESOURCES.danmaku?.review?.reject.label).toBe('拒绝');
    expect(RESOURCES.danmaku?.batchDelete?.path).toBe('danmaku/delete');
  });
});

describe('片库的硬删除', () => {
  const acts = RESOURCES.content?.rowActions ?? [];
  const del = acts.find((a) => a.label === '删除');

  it('单行删除走 vods/delete，body 是批量形状 {ids}', () => {
    expect(del?.path).toBe('vods/delete');
    expect(del?.body({ id: 443 })).toEqual({ ids: [443] });
  });

  it('删除不设 when：在架与已下线都能删', () => {
    // 下架只是 status=offline，行还在库里；硬删除才是真正清走的那一步
    expect(del?.when).toBeUndefined();
  });

  it('是破坏性动作：警示色 + 确认文案写明不可恢复', () => {
    expect(del?.danger).toBe(true);
    expect(del?.confirm).toContain('无法恢复');
  });

  it('批量删除与单行同一条后端路径，量词是「部影片」', () => {
    expect(RESOURCES.content?.batchDelete).toEqual({ path: 'vods/delete', noun: '部影片' });
  });
});
describe('弹幕状态编辑是中文下拉', () => {
  it('选项是 0 待审 / 1 已通过 / 2 已拒绝', () => {
    const field = RESOURCES.danmaku?.fields.find((f) => f.key === 'status');
    expect(field?.type).toBe('select');
    expect(field?.options).toEqual([
      { value: 0, label: '待审' },
      { value: 1, label: '已通过' },
      { value: 2, label: '已拒绝' },
    ]);
  });
});



describe('审核状态筛选', () => {
  it('评论 / 留言：待审 / 已通过 / 已拒绝 / 全部，默认档是待审', () => {
    for (const key of ['comments', 'gbook']) {
      const filter = RESOURCES[key]?.filter;
      expect(filter?.key).toBe('status');
      expect(filter?.options).toEqual([
        { value: 'pending', label: '待审' },
        { value: 'published', label: '已通过' },
        { value: 'rejected', label: '已拒绝' },
        { value: '', label: '全部' },
      ]);
      // 默认档与 defaultFilter 同源：改一处两边一起变，不会筛选显示 A、请求带 B
      expect(filter?.defaultValue).toBe('pending');
      expect(RESOURCES[key]?.defaultFilter).toEqual({ status: filter?.defaultValue });
    }
  });

  it('弹幕：待审 0 / 已通过 1 / 已拒绝 2 / 全部，默认档是 0', () => {
    const filter = RESOURCES.danmaku?.filter;
    expect(filter?.options).toEqual([
      { value: 0, label: '待审' },
      { value: 1, label: '已通过' },
      { value: 2, label: '已拒绝' },
      { value: '', label: '全部' },
    ]);
    expect(filter?.defaultValue).toBe(0);
    expect(RESOURCES.danmaku?.defaultFilter).toEqual({ status: filter?.defaultValue });
  });


  it('默认档必须能在选项里命中，否则下拉只会显示占位符', () => {
    for (const key of ['comments', 'gbook', 'danmaku']) {
      const filter = RESOURCES[key]?.filter;
      const values = (filter?.options ?? []).map((o) => String(o.value));
      expect(values).toContain(String(filter?.defaultValue));
    }
  });

  it('只有审核三件套带筛选，别的资源不会被塞进 status 参数', () => {
    for (const [key, cfg] of Object.entries(RESOURCES)) {
      if (['comments', 'gbook', 'danmaku'].includes(key)) continue;
      expect(cfg.filter).toBeUndefined();
    }
  });
});

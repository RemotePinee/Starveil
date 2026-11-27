import { afterEach, describe, expect, it, vi } from 'vitest';
import { api } from '@/lib/api';
import { fetchCompose, toDiscoverItems } from './fetchCompose';

describe('fetchCompose 发现位取数与状态隔离', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('toDiscoverItems 只保留已发布项并按 sort 升序映射标题与封面', () => {
    const items = toDiscoverItems(
      [
        { id: 2, title: '港片精选', cover: 'https://img/2.jpg', sort: 20, status: 'published' },
        { id: 3, title: '未上线草稿', cover: 'https://img/3.jpg', sort: 1, status: 'draft' },
        { id: 1, title: '周末动作夜', cover: 'https://img/1.jpg', sort: 5, status: 'published' },
      ],
      'title',
    );
    expect(items).toEqual([
      { id: 1, name: '周末动作夜', pic: 'https://img/1.jpg' },
      { id: 2, name: '港片精选', pic: 'https://img/2.jpg' },
    ]);
  });

  it('专题与直播未发布时返回空数组，不拿热度榜影片凑数', async () => {
    vi.spyOn(api, 'get').mockImplementation((path: string) => {
      if (path === 'settings') {
        return Promise.resolve({ list: [{ key: 'home_modules', value: '["banner","hot","topic"]' }] });
      }
      if (path === 'home/blocks') {
        return Promise.resolve({
          list: [{ id: 1, slot: 'hot', status: 'published', category_id: 0, vod_ids: [262426] }],
        });
      }
      return Promise.resolve({ list: [] });
    });

    const data = await fetchCompose();
    expect(data.topics).toEqual([]);
    expect(data.lives).toEqual([]);
  });
});

import { api } from '@/lib/api';
import type { PreviewVod } from '../PhonePreview';
import type { PreviewTrailerConfig, PreviewTrailerItem } from '../WebTrailerPreview';
import {
  ALL_MODULES,
  parseDock,
  parseList,
  type ComposeConfig,
  type Row,
} from './model';

export type ComposeRows = { banners: Row[]; blocks: Row[]; links: Row[] };

export type ComposeData = {
  config: ComposeConfig;
  rows: ComposeRows;
  memberOff: boolean;
  trailer: PreviewTrailerConfig;
  topics: PreviewVod[];
  lives: PreviewVod[];
};

type TrailerAssetRow = PreviewTrailerItem & { picked?: boolean; sort?: number };

export function toDiscoverItems(rows: Row[], labelKey: 'title' | 'name'): PreviewVod[] {
  return rows
    .filter((r) => String(r.status ?? '') === 'published')
    .sort((a, b) => Number(a.sort ?? 0) - Number(b.sort ?? 0))
    .map((r) => ({
      id: Number(r.id ?? 0),
      name: String(r[labelKey] ?? ''),
      pic: String(r.cover ?? ''),
    }));
}

/** fetchCompose 一次取回 settings、首页三张表、预告以及已发布的专题与直播频道。 */
export async function fetchCompose(): Promise<ComposeData> {
  const [settings, banners, blocks, links, trailerCfg, trailerAssets, topicsRes, liveRes] = await Promise.all([
    api.get<{ list: { key: string; value: string }[] }>('settings'),
    api.get<{ list: Row[] }>('home/banners'),
    api.get<{ list: Row[] }>('home/blocks'),
    api.get<{ list: Row[] }>('home/links'),
    api.get<{ mode?: 'plain' | 'matting' }>('trailer/config').catch(() => ({ mode: 'plain' as const })),
    api.get<{ list?: TrailerAssetRow[] }>('trailer/assets').catch(() => ({ list: [] })),
    api.get<{ list?: Row[] }>('topics?limit=20').catch(() => ({ list: [] })),
    api.get<{ list?: Row[] }>('live?limit=20').catch(() => ({ list: [] })),
  ]);
  const map: Record<string, string> = {};
  for (const s of settings.list ?? []) map[s.key] = s.value;

  // 后台没配过（空数组/缺失）时按客户端默认全开，否则整页都是 OFF，像坏了一样
  const saved = parseList(map.home_modules);
  const enabled = saved.length > 0 ? saved : ALL_MODULES;
  const ordered = [
    ...enabled.filter((k) => ALL_MODULES.includes(k)),
    ...ALL_MODULES.filter((k) => !enabled.includes(k)),
  ];
  const trailerItems = (trailerAssets.list ?? [])
    .filter((item) => item.picked)
    .sort((a, b) => Number(a.sort ?? 0) - Number(b.sort ?? 0));

  return {
    config: {
      modules: ordered.map((k) => ({ key: k, on: enabled.includes(k) })),
      dock: parseDock(map.bottom_tabs),
      icons: map.bottom_tab_icons !== '0',
    },
    rows: { banners: banners.list ?? [], blocks: blocks.list ?? [], links: links.list ?? [] },
    memberOff: map.member_enabled === '0',
    trailer: { mode: trailerCfg.mode === 'matting' ? 'matting' : 'plain', items: trailerItems },
    topics: toDiscoverItems(topicsRes.list ?? [], 'title'),
    lives: toDiscoverItems(liveRes.list ?? [], 'name'),
  };
}

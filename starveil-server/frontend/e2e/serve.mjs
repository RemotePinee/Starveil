/*
 * E2E 夹具服务：静态托管 dist + 一套确定性的 /api 响应。
 *
 * 不连真实数据库：E2E 只验证浏览器里的交互契约（解锁面板、弹幕、评论、路由切换），
 * 后端行为由 Go 的契约测试与冒烟负责。媒体地址故意不存在——播放器会走
 * "地址失效 → 重取一次" 的真实分支，不影响其余断言。
 */
import { createServer } from 'node:http';
import { readFile } from 'node:fs/promises';
import { extname, join, normalize } from 'node:path';
import { fileURLToPath } from 'node:url';

const ROOT = fileURLToPath(new URL('../dist/', import.meta.url));
const PORT = Number(process.env.E2E_PORT ?? 4175);

const VOD = {
  vod_id: 7,
  vod_name: '深海测试片',
  vod_pic: '/poster.svg',
  vod_remarks: '更新至 2 集',
  vod_year: '2026',
  vod_area: 'CN',
  vod_score: '8.5',
  vod_hits: 1200,
  vod_blurb: 'E2E 用的测试影片。',
  type_id: 1,
  type_name: '测试分类',
  type_parent_name: '',
};

const DETAIL = {
  ...VOD,
  vod_play_list: [
    {
      sid: 0,
      from: 'test',
      show: '测试线路',
      need_parse: 0,
      has_player: false,
      parse_url: '',
      tip: '',
      url_count: 2,
      urls: [
        { nid: 1, name: '第 1 集', url: '/media/missing.mp4' },
        { nid: 2, name: '第 2 集', url: '/media/missing.mp4', locked: true },
      ],
      player_info: { hongguo: '0', play_locked: '1' },
    },
  ],
};

/** nid=2 默认锁着；解锁后就一直返回已解锁，避免测试顺序互相影响。 */
const state = { unlocked: false, danmu: [], comments: [] };

const ok = (data) => ({ code: 200, msg: 'ok', data });
const MIME = { '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css', '.svg': 'image/svg+xml', '.json': 'application/json' };

function playInfo(nid) {
  const locked = nid === 2 && !state.unlocked;
  return {
    url: locked ? '' : '/media/missing.mp4',
    episode_index: nid,
    locked,
    try_see_seconds: locked ? 300 : 0,
    points_price: locked ? 30 : 0,
    points_balance: state.unlocked ? 70 : 0,
    unlocked: !locked,
  };
}

function readBody(req) {
  return new Promise((resolve) => {
    let raw = '';
    req.on('data', (chunk) => {
      raw += chunk;
    });
    req.on('end', () => resolve(new URLSearchParams(raw)));
  });
}

function api(path, query, body) {
  switch (path) {
    case 'v1.main/site':
      return ok({ name: 'Starveil 测试站', url: '', logo: '', icp: '', keywords: '', description: '' });
    case 'v1.main/startup':
      return ok({
        name: 'Starveil 测试站',
        home_modules: ['banner', 'links', 'blocks', 'featured', 'hot', 'guess'],
        search_hot: [],
        member_enabled: '1',
        force_login: '0',
        shortplay_type_id: 0,
        shortplay_types: [],
        shortplay_tabs: [],
      });
    case 'v1.main/banner':
      return ok({ list: [{ id: 1, title: '顶部测试推荐', subtitle: '副标题', pic: '/poster.svg', vod_id: 7, url: '', style: '' }] });
    case 'v1.main/links':
    case 'v1.main/category':
      return ok({ list: [] });
    case 'v1.main/featured':
    case 'v1.main/hot':
    case 'v1.main/guess':
      return ok({ title: '推荐', subtitle: '', vods: [VOD] });
    case 'v1.vod':
      return ok({ total: 1, page: 1, limit: 24, list: [VOD] });
    case 'v1.vod/detail':
      return ok(DETAIL);
    case 'v1.vod/playUrl':
      return ok(playInfo(Number(query.get('nid') ?? 0)));
    case 'v1.user/checkVodTrySee':
      return ok({
        code: 1,
        msg: '开启试看模式',
        trysee_seconds: 300,
        status: Number(query.get('nid') ?? 0) === 2 && !state.unlocked ? 1 : 0,
        member_enabled: 1,
        can_vip: 1,
        can_points: 1,
        can_ad: 0,
        points_price: 30,
      });
    case 'v1.shortPlay/unlock':
      state.unlocked = true;
      return ok(playInfo(2));
    case 'v1.user/detail':
      return ok({
        user_id: 9,
        user_name: 'tester',
        user_nick_name: '测试用户',
        user_portrait: '',
        user_portrait_thumb: '',
        group_id: 1,
        user_level: '1',
        points: 100,
        user_points: 100,
        user_points_froze: 0,
        user_gold: '0',
        view_seconds: 0,
        is_vip: false,
        user_status: 1,
        user_end_time: 0,
        user_view_count: '0',
        is_agents: '0',
        group: null,
      });
    case 'v1.vod/videoProgress':
      return ok({ vod_id: 7, vod_name: VOD.vod_name, vod_pic: VOD.vod_pic, type_name: '', vod_class: '', source_index: 0, episode_index: 1, progress_sec: 0, updated_at: 0 });
    case 'v1.user/viewSeconds':
      return ok({ score: '0' });
    case 'v1.danmu':
      if (body) {
        state.danmu.push(body.get('text'));
        return ok(null);
      }
      return ok({ total: 1, list: [{ danmaku_id: 1, danmaku_time: 0, danmaku_type: 0, danmaku_color: '#FFFFFF', danmaku_text: '测试弹幕', user_name: 'tester', danmaku_send_time: 1, pending: false }] });
    case 'v1.comment':
      if (body) {
        state.comments.push(body.get('content'));
        return ok(null);
      }
      return ok({ total: 0, page: 1, limit: 20, list: [] });
    case 'v1.comment/vote':
      return ok({ comment_id: Number(body?.get('comment_id') ?? 1), up_count: 1, down_count: 0, my_vote: 1 });
    default:
      return ok(null);
  }
}

const server = createServer(async (req, res) => {
  const url = new URL(req.url ?? '/', 'http://127.0.0.1');
  const path = decodeURIComponent(url.pathname);

  if (path.startsWith('/api/')) {
    const apiPath = path.slice('/api/'.length);
    const authorized = (req.headers.cookie ?? '').includes('user_check=ok');
    if (apiPath === 'v1.user/detail' && !authorized) {
      res.writeHead(401, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ code: 401, msg: '请先登录', data: null }));
      return;
    }
    const body = req.method === 'POST' ? await readBody(req) : null;
    res.writeHead(200, { 'Content-Type': 'application/json' });
    res.end(JSON.stringify(api(apiPath, url.searchParams, body)));
    return;
  }

  if (path === '/poster.svg') {
    res.writeHead(200, { 'Content-Type': 'image/svg+xml' });
    res.end('<svg xmlns="http://www.w3.org/2000/svg" width="400" height="600"><rect width="400" height="600" fill="#111"/></svg>');
    return;
  }
  if (path.startsWith('/media/')) {
    res.writeHead(404);
    res.end();
    return;
  }

  const safe = normalize(path).replace(/^([/\\])+/, '');
  const file = join(ROOT, safe || 'index.html');
  try {
    const data = await readFile(file);
    res.writeHead(200, { 'Content-Type': MIME[extname(file)] ?? 'application/octet-stream' });
    res.end(data);
  } catch {
    // SPA 回退：/watch/... 这类路由磁盘上没有文件。
    const html = await readFile(join(ROOT, 'index.html'));
    res.writeHead(200, { 'Content-Type': 'text/html' });
    res.end(html);
  }
});

server.listen(PORT, '127.0.0.1', () => {
  console.log(`e2e fixture on http://127.0.0.1:${PORT}`);
});

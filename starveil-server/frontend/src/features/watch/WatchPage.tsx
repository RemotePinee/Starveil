import { useEffect, useMemo, useRef, useState } from 'react';
import { useLocation, useParams } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { DeviceMobile, FilmSlate, WarningCircle } from '@phosphor-icons/react';
import { useSession, sessionKeys } from '@/shared/api/auth';
import { ApiError } from '@/shared/api/client';
import { addViewSeconds, saveWatchProgress, unlockEpisode, watchKeys } from '@/shared/api/play';
import { fetchDanmu, sendDanmu, socialKeys } from '@/shared/api/social';
import { fetchVodPage } from '@/shared/api/vod';
import type { PlaySource } from '@/shared/api/types';
import { safeFrameUrl, vodHref } from '@/shared/lib/format';
import { ErrorState, PageLoading } from '@/shared/ui/States';
import { buttonClass } from '@/shared/ui/Button';
import { Player, type PlayerController, type PlayerDanmaku } from './Player';
import { EpisodeRail } from './EpisodeRail';
import { WatchToolbar } from './WatchToolbar';
import { DEFAULT_DANMU_CONFIG, type DanmuConfig } from './DanmuControls';
import { DanmuComposer } from './DanmuComposer';
import { RelatedRail, WatchInfo } from './WatchInfo';
import { UnlockPanel } from './UnlockPanel';
import { CommentsPanel } from './CommentsPanel';
import { toId, usePlayInfo, useResumePoint, useTrySee, useWatchDetail } from './useWatch';

const REPORT_INTERVAL = 15_000;

export function WatchPage() {
  const params = useParams({ from: '/watch/$vodId/$sid/$nid' });
  const vodId = toId(params.vodId);
  const sid = toId(params.sid);
  const nid = toId(params.nid);
  const location = useLocation();

  const detail = useWatchDetail(vodId);
  const play = usePlayInfo(vodId, sid, nid);
  const trySee = useTrySee(vodId, nid);
  const resumeAt = useResumePoint(vodId, sid, nid);
  const session = useSession();
  const queryClient = useQueryClient();
  const related = useQuery({
    queryKey: ['watch', 'related', detail.data?.type_id],
    queryFn: () => fetchVodPage({ type: detail.data?.type_id, page: 1, limit: 12 }),
    enabled: Boolean(detail.data?.type_id),
    staleTime: 5 * 60 * 1000,
    retry: 1,
  });

  const timeRef = useRef(0);
  const reportRef = useRef({ wall: 0 });
  const expiredTries = useRef(0);

  const [paywall, setPaywall] = useState(false);
  const [unlockNotice, setUnlockNotice] = useState('');
  const [danmuNotice, setDanmuNotice] = useState('');
  const [danmuText, setDanmuText] = useState('');

  const [danmuOn, setDanmuOn] = useState(true);
  const [danmuConfig, setDanmuConfig] = useState<DanmuConfig>(DEFAULT_DANMU_CONFIG);
  const [fatal, setFatal] = useState('');
  const danmuController = useRef<PlayerController | null>(null);

  const applyDanmuConfig = (config: DanmuConfig) => {
    const controller = danmuController.current;
    if (!controller) return;
    controller.setDanmakuOpacity(config.opacity);
    controller.setDanmakuArea({ start: config.areaStart / 100, end: config.areaEnd / 100 });
    // 速度 100% = 4 秒穿过屏幕，0% = 12 秒。
    controller.setDanmakuSpeed(12 - (config.speed / 100) * 8);
    controller.setDanmakuMask('top', config.maskTop);
    controller.setDanmakuMask('scroll', config.maskScroll);
    controller.setDanmakuMask('bottom', config.maskBottom);
  };

  const updateDanmuConfig = (patch: Partial<DanmuConfig>) => {
    const next = { ...danmuConfig, ...patch };
    setDanmuConfig(next);
    applyDanmuConfig(next);
  };

  const source: PlaySource | undefined = useMemo(
    () => detail.data?.vod_play_list.find((item) => item.sid === sid) ?? detail.data?.vod_play_list[0],
    [detail.data?.vod_play_list, sid],
  );

  const info = play.data;
  const mediaURL = info?.url ?? '';
  const trialSecs = info?.locked ? info.try_see_seconds : 0;
  const isParseLine = (source?.need_parse ?? 0) === 1;
  // 红果中转 MP4 由 App 的 DataSource 解密；浏览器没有解密器，直接播只会黑屏。
  // 命中后台配置的规则就明确提示，不把加密流塞进 <video>。
  const hongguoPatterns = (source?.player_info?.hongguo_match ?? '')
    .split(',')
    .map((item) => item.trim())
    .filter(Boolean);
  // 用详情里的原始集地址判断，而不是 playUrl 的签名地址：锁着的集 playUrl 是空的，
  // 拿它判断会漏掉「还没解锁、但本来就是红果源」的情况。
  const episodeURL = source?.urls.find((episode) => episode.nid === nid)?.url ?? '';
  const needsAppDecrypt =
    source?.player_info?.hongguo === '1' &&
    hongguoPatterns.some((pattern) => (episodeURL || mediaURL).includes(pattern));
  // 锁着且完全没有地址（或试看到点）：面板常驻，直到解锁或换集。
  // 红果源在网页端即使解锁也播不了，不弹付费墙，直接给去 App 的提示。
  const paywallOpen = (paywall || (Boolean(info?.locked) && !mediaURL)) && !isParseLine && !needsAppDecrypt;

  useEffect(() => {
    const name = detail.data?.vod_name;
    document.title = name ? `${name} · 播放` : '播放 · Starveil';
  }, [detail.data?.vod_name]);

  useEffect(() => {
    expiredTries.current = 0;
    setFatal('');
  }, [mediaURL]);

  // 换集/换线路：清掉上一集的付费墙与提示，否则新的一集会顶着旧面板。
  useEffect(() => {
    setPaywall(false);
    setUnlockNotice('');
  }, [vodId, sid, nid]);

  const report = (position: number, force = false) => {
    if (!session.data || !detail.data) return;
    const now = Date.now();
    const last = reportRef.current;
    if (!force && now - last.wall < REPORT_INTERVAL) return;
    const watched = Math.min(20, Math.max(0, Math.round((now - last.wall) / 1000)));
    reportRef.current = { wall: now };
    void saveWatchProgress({
      vodId,
      sid,
      nid,
      positionSec: position,
      vodName: detail.data.vod_name,
      vodPic: detail.data.vod_pic,
    }).catch(() => undefined);
    if (watched > 0) void addViewSeconds(watched).catch(() => undefined);
  };

  // 离开页面补一次：浏览器不保证异步请求完成，失败就算了，下一集还会覆盖进度。
  const reportRefFn = useRef(report);
  useEffect(() => {
    reportRefFn.current = report;
  });
  useEffect(() => () => reportRefFn.current(timeRef.current, true), []);

  const unlock = useMutation({
    mutationFn: () => unlockEpisode(vodId, nid),
    onSuccess: () => {
      // 解锁响应只带余额与 unlocked 标记，不带签名地址：必须重取 playUrl，
      // 直接 setQueryData 会把 url 覆盖成空串，页面会显示"暂无可用地址"。
      setPaywall(false);
      setUnlockNotice('');
      void play.refetch();
      void queryClient.invalidateQueries({ queryKey: sessionKeys.me() });
      void queryClient.invalidateQueries({ queryKey: watchKeys.trySee(vodId, nid) });
    },
    onError: (error) => {
      if (error instanceof ApiError && error.code === 401) {
        setUnlockNotice('登录已过期，请重新登录');
        return;
      }
      setUnlockNotice(error instanceof ApiError ? error.message : '解锁失败，请稍后重试');
    },
  });

  const danmu = useQuery({
    queryKey: socialKeys.danmu(vodId, sid, nid),
    queryFn: () => fetchDanmu(vodId, sid, nid),
    enabled: vodId > 0 && nid > 0,
    refetchInterval: 10_000,
    staleTime: 0,
    retry: 1,
  });

  const send = useMutation({
    mutationFn: (draft: { text: string; type: number; color: string }) =>
      sendDanmu({ vodId, sid, nid, text: draft.text, at: timeRef.current, type: draft.type, color: draft.color }),
    onSuccess: () => {
      setDanmuNotice('弹幕已提交，审核通过后可见');
      void queryClient.invalidateQueries({ queryKey: socialKeys.danmu(vodId, sid, nid) });
    },
    onError: (error) => {
      if (error instanceof ApiError && error.code === 401) {
        setDanmuNotice('请先登录再发弹幕');
        return;
      }
      setDanmuNotice(error instanceof ApiError ? error.message : '弹幕发送失败');
    },
  });

  async function submitDanmu(mode: 0 | 1 | 2, color: string) {
    const text = danmuText.trim().slice(0, 200);
    if (!text) return;
    if (!session.data) {
      setDanmuNotice('登录后才能发弹幕');
      return;
    }
    try {
      await send.mutateAsync({ text, type: mode, color });
      danmuController.current?.sendDanmaku(text, mode, color);
      setDanmuText('');
    } catch {
      // 发送失败的具体文案由 send.onError 写入 danmuNotice。
    }
  }

  const expired = () => {
    if (expiredTries.current >= 2) {
      setFatal('播放失败，刷新页面后重试。');
      return;
    }
    expiredTries.current += 1;
    void play.refetch();
  };

  // Hooks 必须早于任何条件 return：这个列表由 XGPlayer Danmu 插件渲染。
  const items = danmu.data?.list ?? [];
  const danmaku = useMemo<PlayerDanmaku[]>(
    () =>
      items
        .filter((item) => !item.pending)
        .map((item) => ({
          text: item.danmaku_text,
          time: item.danmaku_time,
          mode: (item.danmaku_type === 1 || item.danmaku_type === 2 ? item.danmaku_type : 0) as 0 | 1 | 2,
          color: item.danmaku_color || undefined,
        })),
    [items],
  );
  const visibleDanmaku = useMemo(
    () =>
      danmaku.filter(
        (item) => !danmuConfig.blocked.some((word) => item.text.toLowerCase().includes(word.toLowerCase())),
      ),
    [danmaku, danmuConfig.blocked],
  );

  if (!vodId || !nid) {
    return (
      <main className="screen-pad">
        <div className="page-shell-narrow">
          <ErrorState message="播放参数不完整" />
        </div>
      </main>
    );
  }
  if (detail.isLoading) return <PageLoading />;
  if (detail.isError || !detail.data) {
    return (
      <main className="screen-pad">
        <div className="page-shell-narrow">
          <ErrorState message="影片信息加载失败" onRetry={() => void detail.refetch()} />
        </div>
      </main>
    );
  }

  const points = session.data?.points ?? session.data?.user_points ?? 0;
  const canPoints = (trySee.data?.can_points ?? 0) === 1;
  const canVip = (trySee.data?.can_vip ?? 0) === 1;
  const redirect = location.pathname;
  const episode = source?.urls.find((item) => item.nid === nid);
  const parseSrc = (() => {
    if (!isParseLine || !source?.parse_url || !episode?.url) return '';
    const target = source.parse_url + (/[&#]/.test(episode.url) ? encodeURIComponent(episode.url) : episode.url);
    return safeFrameUrl(target);
  })();

  return (
    <main className="bg-canvas pt-[4.75rem]">
      <div className="watch-shell pb-20 pt-5">
        <div className="watch-stage">
          <div className="min-w-0 overflow-hidden rounded-xl bg-surface/40">
            <div className="relative aspect-video w-full">
              {isParseLine && parseSrc ? (
                <iframe
                  src={parseSrc}
                  title={`${detail.data.vod_name} 解析播放`}
                  className="size-full"
                  allow="autoplay; fullscreen; encrypted-media; picture-in-picture"
                  allowFullScreen
                  referrerPolicy="origin"
                  sandbox="allow-same-origin allow-scripts allow-forms allow-popups allow-presentation"
                />
              ) : isParseLine ? (
                <div className="grid size-full place-items-center px-6 text-center">
                  <div className="max-w-md">
                    <span className="mx-auto grid size-14 place-items-center rounded-pill bg-raised text-tertiary">
                      <FilmSlate className="size-6" aria-hidden />
                    </span>
                    <p className="mt-4 text-body text-primary">这条线路缺少解析地址，暂时无法播放。</p>
                    <a href={vodHref(vodId)} className={buttonClass('secondary', 'md', 'mt-5')}>
                      返回详情
                    </a>
                  </div>
                </div>
              ) : needsAppDecrypt ? (
                <div className="grid size-full place-items-center px-6 text-center">
                  <div className="max-w-md">
                    <span className="mx-auto grid size-14 place-items-center rounded-pill bg-accent-soft text-accent">
                      <DeviceMobile className="size-6" aria-hidden />
                    </span>
                    <p className="mt-4 text-title font-medium text-primary">这条线路需要 App 播放</p>
                    <p className="mt-2 text-kicker leading-6 text-secondary">
                      红果片源在 App 端解密播放，网页播放器不支持。请打开 Starveil App，搜索片名「
                      {detail.data.vod_name}」继续观看。
                    </p>
                    <p className="mt-4 text-micro text-tertiary">同一账号的收藏与进度在 App 上会接着走。</p>
                  </div>
                </div>
              ) : mediaURL && !session.isLoading ? (
                <>
                  <Player
                    key={`${sid}-${nid}`}
                    src={mediaURL}
                    poster={detail.data.vod_pic}
                    title={detail.data.vod_name}
                    startAt={resumeAt}
                    limitSec={trialSecs}
                    danmaku={visibleDanmaku}
                    onController={(controller) => {
                      danmuController.current = controller;
                      applyDanmuConfig(danmuConfig);
                      if (!danmuOn) controller.toggleDanmaku();
                    }}
                    onTime={(seconds) => {
                      timeRef.current = seconds;
                      report(seconds);
                    }}
                    onPause={(seconds) => {
                      timeRef.current = seconds;
                      report(seconds, true);
                    }}
                    onLimit={() => {
                      report(timeRef.current, true);
                      setPaywall(true);
                    }}
                    onExpired={expired}
                  />
                </>
              ) : (
                <div className="grid size-full place-items-center px-6 text-center">
                  {play.isLoading || session.isLoading || paywallOpen ? (
                    <span className="size-12 animate-pulse rounded-pill bg-raised" />
                  ) : (
                    <div>
                      <WarningCircle className="mx-auto size-8 text-tertiary" aria-hidden />
                      <p className="mt-3 text-body text-primary">
                        {play.isError ? '播放地址获取失败' : '本集暂无可用地址'}
                      </p>
                      {!play.isError ? (
                        <button
                          type="button"
                          onClick={() => void play.refetch()}
                          className={buttonClass('secondary', 'sm', 'mt-4')}
                        >
                          重新获取
                        </button>
                      ) : null}
                    </div>
                  )}
                </div>
              )}

              {fatal ? (
                <p className="absolute inset-x-0 bottom-3 mx-auto w-fit rounded-pill bg-scrim px-4 py-2 text-micro text-danger backdrop-blur">
                  {fatal}
                </p>
              ) : null}

              {paywallOpen ? (
                <UnlockPanel
                  pointsPrice={info?.points_price ?? trySee.data?.points_price ?? 0}
                  points={points}
                  loggedIn={Boolean(session.data)}
                  canPoints={canPoints}
                  canVip={canVip}
                  busy={unlock.isPending}
                  notice={unlockNotice}
                  redirect={redirect}
                  onUnlock={() => unlock.mutate()}
                />
              ) : null}
            </div>

            <div className="watch-toolbar justify-between gap-4 bg-surface/30">
              <WatchToolbar vodId={vodId} redirect={location.pathname} loggedIn={Boolean(session.data)} />
              <DanmuComposer
                controls={{
                  enabled: danmuOn,
                  config: danmuConfig,
                  onToggle: () => {
                    setDanmuOn((value) => !value);
                    danmuController.current?.toggleDanmaku();
                  },
                  onChange: updateDanmuConfig,
                  onReset: () => {
                    setDanmuConfig(DEFAULT_DANMU_CONFIG);
                    applyDanmuConfig(DEFAULT_DANMU_CONFIG);
                  },
                }}
                value={danmuText}
                onChange={setDanmuText}
                onSubmit={(mode, color) => void submitDanmu(mode, color)}
                loggedIn={Boolean(session.data)}
                redirect={location.pathname}
              />
            </div>
          </div>

          <aside className="watch-side min-w-0 overflow-hidden">
            <div className="p-6">
              {source ? (
                <EpisodeRail bare vodId={vodId} sources={detail.data.vod_play_list} sid={source.sid} nid={nid} />
              ) : (
                <p className="text-body text-secondary">暂无可播放线路。</p>
              )}
            </div>
          </aside>
        </div>

        {danmuNotice ? (
          <p role="status" className="mt-3 text-micro leading-5 text-tertiary">
            {danmuNotice}
          </p>
        ) : null}

        <WatchInfo vodId={vodId} data={detail.data} source={source} episodeName={episode?.name} />

        <div className="watch-inline mt-6">
          {source ? (
            <EpisodeRail bare layout="inline" vodId={vodId} sources={detail.data.vod_play_list} sid={source.sid} nid={nid} />
          ) : (
            <p className="text-body text-secondary">暂无可播放线路。</p>
          )}
        </div>

        <RelatedRail vodId={vodId} related={related.data?.list ?? []} />

        <section id="comments" className="mt-10">
          <CommentsPanel vodId={vodId} embedded />
        </section>

      </div>
    </main>
  );
}

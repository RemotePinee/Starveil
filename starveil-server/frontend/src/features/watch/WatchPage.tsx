import { useEffect, useMemo, useRef, useState } from 'react';
import { useLocation, useNavigate, useParams } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { WarningCircle } from '@phosphor-icons/react';
import { useSession, sessionKeys } from '@/shared/api/auth';
import { useStartup } from '@/shared/api/config';
import { ApiError } from '@/shared/api/client';
import { unlockEpisode, watchKeys } from '@/shared/api/play';
import { fetchDanmu, sendDanmu, socialKeys } from '@/shared/api/social';
import type { PlaySource } from '@/shared/api/types';
import { safeFrameUrl } from '@/shared/lib/format';
import { isShortPlayCategory } from '@/shared/lib/shortplay';
import { ErrorState, WatchSkeleton } from '@/shared/ui/States';
import { buttonClass } from '@/shared/ui/Button';
import { Player, type PlayerController, type PlayerDanmaku } from './Player';
import { EpisodeRail } from './EpisodeRail';
import { DEFAULT_DANMU_CONFIG, type DanmuConfig } from './DanmuControls';
import { WatchInfo } from './WatchInfo';
import { UnlockPanel } from './UnlockPanel';
import { WatchActionBar } from './WatchActionBar';
import { WatchBelow } from './WatchBelow';
import { NeedsApp, ParseUnavailable } from './WatchFallbacks';
import {
  toId,
  usePlayInfo,
  useProgressReporter,
  useReportVodPlay,
  useResumePoint,
  useTrySee,
  useWatchDetail,
} from './useWatch';
import { buildPlayerStandby, isDetailAutoplayEnabled } from './watchPlayback';
import { playErrorText, playRetryable } from './playErrors';

export function WatchPage() {
  const params = useParams({ from: '/watch/$vodId/$sid/$nid' });
  const navigate = useNavigate();
  const vodId = toId(params.vodId);
  const sid = toId(params.sid);
  const nid = toId(params.nid);
  const location = useLocation();

  const detail = useWatchDetail(vodId);
  const play = usePlayInfo(vodId, sid, nid);
  const trySee = useTrySee(vodId, nid);
  const resumeAt = useResumePoint(vodId, sid, nid);
  const reportPlay = useReportVodPlay(vodId, sid, nid);
  const { timeRef, report } = useProgressReporter(vodId, sid, nid, detail.data);
  const session = useSession();
  const startup = useStartup();
  const queryClient = useQueryClient();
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
  // 红果中转 MP4 要 App 的 DataSource 解密；浏览器没有解密器，塞进 <video> 只会黑屏。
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
  // 短剧一律引导到 App：按后台配置的分类判定，不看线路与片源（河马源其实能播，但不开先例）
  const shortplayOnly = isShortPlayCategory(detail.data?.type_id, startup.data);
  const needsApp = needsAppDecrypt || shortplayOnly;
  // 锁着且没有地址（或试看到点）：面板常驻；要去 App 的两种情形不弹付费墙。
  const paywallOpen = (paywall || (Boolean(info?.locked) && !mediaURL)) && !isParseLine && !needsApp;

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
    meta: { silent: true },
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
  if (detail.isLoading) return <WatchSkeleton />;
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
  const canAd = (trySee.data?.can_ad ?? 0) === 1;
  const sections = startup.data?.detail_sections;
  const commentsOn = sections?.comment !== 0;
  const redirect = location.pathname;
  const episode = source?.urls.find((item) => item.nid === nid);
  const detailAutoplay = isDetailAutoplayEnabled(startup.data);
  const standbyInfo = buildPlayerStandby({
    title: detail.data.vod_name,
    episodeTitle: episode?.name,
    sourceLabel: source?.show || source?.from,
    year: detail.data.vod_year,
    area: detail.data.vod_area,
    resumeSec: resumeAt,
  });
  const danmuBar = {
    enabled: danmuOn,
    config: danmuConfig,
    text: danmuText,
    loggedIn: Boolean(session.data),
    redirect,
    onToggle: () => {
      setDanmuOn((value) => !value);
      danmuController.current?.toggleDanmaku();
    },
    onChange: updateDanmuConfig,
    onReset: () => {
      setDanmuConfig(DEFAULT_DANMU_CONFIG);
      applyDanmuConfig(DEFAULT_DANMU_CONFIG);
    },
    onText: setDanmuText,
    onSubmit: (mode: 0 | 1 | 2, color: string) => void submitDanmu(mode, color),
  };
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
                <ParseUnavailable vodId={vodId} />
              ) : needsApp ? (
                <NeedsApp name={detail.data.vod_name} kind={shortplayOnly ? 'shortplay' : 'hongguo'} />
              ) : mediaURL && !session.isLoading && !startup.isLoading ? (
                <Player
                  key={`${sid}-${nid}`}
                  src={mediaURL}
                  poster=""
                  title={detail.data.vod_name}
                  autoplay={detailAutoplay}
                  standby={standbyInfo}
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
                  onPlay={reportPlay}
                  onLimit={() => {
                    report(timeRef.current, true);
                    setPaywall(true);
                  }}
                  onExpired={expired}
                  lines={play.data?.lines}
                  onLineChange={(line) => {
                    // 自动换源成功：把 URL 的 sid 换成新线路，让 EpisodeRail 高亮和续播记录跟随。
                    // 用 replace 不 push：用户返回时不该回到坏线路。
                    void navigate({
                      to: '/watch/$vodId/$sid/$nid',
                      params: { vodId: String(vodId), sid: String(line.sid), nid: String(nid) },
                      replace: true,
                    });
                  }}
                />
              ) : (
                <div className="grid size-full place-items-center px-6 text-center">
                  {play.isLoading || session.isLoading || startup.isLoading || paywallOpen ? (
                    paywallOpen ? null : (
                      <div className="flex flex-col items-center gap-3">
                        <span className="size-10 animate-spin rounded-full border-2 border-primary/20 border-t-accent" />
                        <span className="text-micro tracking-wide text-secondary">正在准备播放…</span>
                      </div>
                    )
                  ) : (
                    <div>
                      <WarningCircle className="mx-auto size-8 text-tertiary" aria-hidden />
                      <p className="mt-3 text-body text-primary">
                        {play.isError ? playErrorText(play.error) : '本集暂无可用地址'}
                      </p>
                      {playRetryable(play.error) ? (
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
                  vodId={vodId}
                  nid={nid}
                  pointsPrice={info?.points_price ?? trySee.data?.points_price ?? 0}
                  points={points}
                  loggedIn={Boolean(session.data)}
                  canPoints={canPoints}
                  canVip={canVip}
                  canAd={canAd}
                  busy={unlock.isPending}
                  notice={unlockNotice}
                  redirect={redirect}
                  onUnlock={() => unlock.mutate()}
                  onAdUnlocked={() => {
                    void play.refetch();
                    void queryClient.invalidateQueries({ queryKey: sessionKeys.me() });
                    void queryClient.invalidateQueries({ queryKey: watchKeys.trySee(vodId, nid) });
                  }}
                />
              ) : null}
            </div>

            <WatchActionBar
              vodId={vodId}
              redirect={redirect}
              loggedIn={Boolean(session.data)}
              showComments={commentsOn}
              danmu={danmuBar}
            />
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

        <WatchInfo
          vodId={vodId}
          data={detail.data}
          source={source}
          episodeName={episode?.name}
          showScore={sections?.score !== 0}
        />

        <div className="watch-inline mt-6">
          {source ? (
            <EpisodeRail bare layout="inline" vodId={vodId} sources={detail.data.vod_play_list} sid={source.sid} nid={nid} />
          ) : (
            <p className="text-body text-secondary">暂无可播放线路。</p>
          )}
        </div>

        <WatchBelow
          vodId={vodId}
          typeId={detail.data.type_id}
          relatedVods={detail.data.vod_related}
          showRelated={sections?.recommend !== 0}
          showComments={commentsOn}
        />
      </div>
    </main>
  );
}

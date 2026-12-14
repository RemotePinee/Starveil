import { useCallback, useMemo, useRef, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/shared/api/client';
import { fetchDanmu, sendDanmu, socialKeys } from '@/shared/api/social';
import type { PlayerController, PlayerDanmaku } from '@/shared/player/types';
import { DEFAULT_DANMU_CONFIG, type DanmuConfig } from './DanmuControls';
import { useDanmuSettings } from './useDanmuSettings';

type Options = {
  vodId: number;
  sid: number;
  nid: number;
  loggedIn: boolean;
  redirect: string;
  active: boolean;
  getCurrentTime: () => number;
};

/** 播放页弹幕全生命周期：本地持久化偏好、按需查询、过滤屏蔽词、发送与播放器绑定。 */
export function useWatchDanmu({ vodId, sid, nid, loggedIn, redirect, active, getCurrentTime }: Options) {
  const queryClient = useQueryClient();
  const controllerRef = useRef<PlayerController | null>(null);
  const [danmuNotice, setDanmuNotice] = useState('');
  const [danmuText, setDanmuText] = useState('');
  const { danmuOn, danmuConfig, toggleEnabled, updateConfig, resetConfig } = useDanmuSettings();

  const applyDanmuConfig = useCallback((config: DanmuConfig) => {
    const controller = controllerRef.current;
    if (!controller) return;
    controller.setDanmakuOpacity(config.opacity);
    controller.setDanmakuArea({ start: config.areaStart / 100, end: config.areaEnd / 100 });
    controller.setDanmakuSpeed(12 - (config.speed / 100) * 8);
    controller.setDanmakuMask('top', config.maskTop);
    controller.setDanmakuMask('scroll', config.maskScroll);
    controller.setDanmakuMask('bottom', config.maskBottom);
  }, []);

  const bindController = useCallback(
    (controller: PlayerController) => {
      controllerRef.current = controller;
      applyDanmuConfig(danmuConfig);
      if (!danmuOn) controller.toggleDanmaku();
    },
    [applyDanmuConfig, danmuConfig, danmuOn],
  );

  // 仅站内直链播放且开启弹幕时拉取，取消 10s 轮询避免播放期清空在飞弹幕。
  const danmuQuery = useQuery({
    queryKey: socialKeys.danmu(vodId, sid, nid),
    queryFn: () => fetchDanmu(vodId, sid, nid),
    enabled: vodId > 0 && nid > 0 && danmuOn && active,
    meta: { silent: true },
    staleTime: 60 * 1000,
    retry: 1,
  });

  const send = useMutation({
    mutationFn: (draft: { text: string; type: number; color: string }) =>
      sendDanmu({
        vodId,
        sid,
        nid,
        text: draft.text,
        at: getCurrentTime(),
        type: draft.type,
        color: draft.color,
      }),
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

  const submitDanmu = async (mode: 0 | 1 | 2, color: string) => {
    const text = danmuText.trim().slice(0, 200);
    if (!text) return;
    if (!loggedIn) {
      setDanmuNotice('登录后才能发弹幕');
      return;
    }
    try {
      await send.mutateAsync({ text, type: mode, color });
      controllerRef.current?.sendDanmaku(text, mode, color);
      setDanmuText('');
    } catch {
      // 发送失败文案由 send.onError 写入 danmuNotice。
    }
  };

  const items = danmuQuery.data?.list ?? [];
  const visibleDanmaku = useMemo<PlayerDanmaku[]>(() => {
    const blocked = danmuConfig.blocked.map((word) => word.toLowerCase());
    return items
      .filter((item) => !item.pending)
      .filter((item) => !blocked.some((word) => item.danmaku_text.toLowerCase().includes(word)))
      .map((item) => ({
        text: item.danmaku_text,
        time: item.danmaku_time,
        mode: (item.danmaku_type === 1 || item.danmaku_type === 2 ? item.danmaku_type : 0) as 0 | 1 | 2,
        color: item.danmaku_color || undefined,
      }));
  }, [items, danmuConfig.blocked]);

  const danmuBar = {
    enabled: danmuOn,
    config: danmuConfig,
    text: danmuText,
    loggedIn,
    redirect,
    onToggle: () => {
      toggleEnabled();
      controllerRef.current?.toggleDanmaku();
    },
    onChange: (patch: Partial<DanmuConfig>) => {
      const next = updateConfig(patch);
      applyDanmuConfig(next);
    },
    onReset: () => {
      resetConfig();
      applyDanmuConfig(DEFAULT_DANMU_CONFIG);
    },
    onText: setDanmuText,
    onSubmit: (mode: 0 | 1 | 2, color: string) => void submitDanmu(mode, color),
  };

  return { visibleDanmaku, danmuBar, danmuNotice, bindController };
}

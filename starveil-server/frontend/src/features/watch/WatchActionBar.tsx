import type { DanmuConfig } from './DanmuControls';
import { DanmuComposer } from './DanmuComposer';
import { WatchToolbar } from './WatchToolbar';

type DanmuBar = {
  enabled: boolean;
  config: DanmuConfig;
  text: string;
  loggedIn: boolean;
  redirect: string;
  onToggle: () => void;
  onChange: (patch: Partial<DanmuConfig>) => void;
  onReset: () => void;
  onText: (value: string) => void;
  onSubmit: (mode: 0 | 1 | 2, color: string) => void;
};

type Props = {
  vodId: number;
  sid: number;
  nid: number;
  redirect: string;
  loggedIn: boolean;
  showComments: boolean;
  danmu: DanmuBar;
};

/** 播放器下沿：账号动作 + 弹幕输入。 */
export function WatchActionBar({ vodId, sid, nid, redirect, loggedIn, showComments, danmu }: Props) {
  return (
    <div className="watch-toolbar justify-between gap-4">
      <WatchToolbar vodId={vodId} sid={sid} nid={nid} redirect={redirect} loggedIn={loggedIn} showComments={showComments} />
      <DanmuComposer
        controls={{
          enabled: danmu.enabled,
          config: danmu.config,
          onToggle: danmu.onToggle,
          onChange: danmu.onChange,
          onReset: danmu.onReset,
        }}
        value={danmu.text}
        onChange={danmu.onText}
        onSubmit={danmu.onSubmit}
        loggedIn={danmu.loggedIn}
        redirect={danmu.redirect}
      />
    </div>
  );
}

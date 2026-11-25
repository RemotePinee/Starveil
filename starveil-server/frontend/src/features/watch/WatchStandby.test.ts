import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { WatchStandby } from './WatchStandby';

describe('WatchStandby', () => {
  it('renders poster-free editorial theater standby with clean metadata and resume cue', () => {
    const html = renderToStaticMarkup(
      createElement(WatchStandby, {
        info: {
          title: '凡人修仙传',
          kicker: '星幕高清 · 第1集',
          meta: ['2020', '中国大陆'],
          resumeLabel: '00:24',
        },
        reason: 'manual',
        onPlay: () => undefined,
      }),
    );

    expect(html).not.toContain('<img');
    expect(html).not.toContain('自动播放已关闭');
    expect(html).toContain('data-standby-reason="manual"');
    expect(html).toContain('凡人修仙传');
    expect(html).toContain('星幕高清 · 第1集');
    expect(html).toContain('继续观看 · 00:24');
  });

  it('renders discreet audio-enable whisper when unmuted autoplay was prevented', () => {
    const html = renderToStaticMarkup(
      createElement(WatchStandby, {
        info: {
          title: '爱在无尽夏',
          kicker: '正片就绪',
          meta: [],
        },
        reason: 'blocked',
        onPlay: () => undefined,
      }),
    );

    expect(html).not.toContain('<img');
    expect(html).toContain('data-standby-reason="blocked"');
    expect(html).toContain('点击画面开启有声播放');
  });
});

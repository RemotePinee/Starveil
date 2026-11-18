/*
 * 直接播放直链媒体。
 *
 * - HLS（.m3u8）：Safari/iOS 原生支持，其它浏览器用随包提供的 hls.js（light 版）。
 * - MP4 / WebM：交给原生 <video>。
 *
 * 这里不做"猜要不要解析"：页面上的 kind 由服务端判定（vod.Source.PlayKind），
 * 前端只按 kind 渲染。重复判断一次就是第二套口径。
 */
(function () {
  var stage = document.querySelector('.stage');
  if (!stage || stage.dataset.kind !== 'direct') return;

  var video = document.getElementById('player');
  var hint = document.getElementById('hint');
  var url = stage.dataset.media || '';
  if (!video || !url) return;

  function fail(message) {
    if (!hint) return;
    hint.hidden = false;
    hint.textContent = message;
  }

  var isHls = /\.m3u8($|[?#])/i.test(url);
  /*
   * 优先 hls.js，而不是"先问 canPlayType"：部分 Chromium 对
   * application/vnd.apple.mpegurl 回 "maybe"，但它并没有 HLS 解复用器，
   * 走原生 src 会得到一个 MEDIA_ERR_SRC_NOT_SUPPORTED 的黑屏。
   * Safari 没有 MSE（Hls.isSupported() === false），自然落到原生分支。
   */
  var canNative = video.canPlayType('application/vnd.apple.mpegurl') !== '';

  if (isHls && window.Hls && window.Hls.isSupported()) {
    var hls = new window.Hls({ enableWorker: true, lowLatencyMode: false });
    hls.on(window.Hls.Events.ERROR, function (_event, data) {
      if (!data || !data.fatal) return;
      // 网络错误先让 hls.js 自己重试，恢复不了再提示；媒体错误直接换线提示
      if (data.type === window.Hls.ErrorTypes.NETWORK_ERROR) {
        hls.startLoad();
        return;
      }
      if (data.type === window.Hls.ErrorTypes.MEDIA_ERROR) {
        hls.recoverMediaError();
        return;
      }
      hls.destroy();
      fail('这条线路播放失败，换一条线路试试。');
    });
    hls.loadSource(url);
    hls.attachMedia(video);
    video.addEventListener('error', function () {
      fail('这条线路播放失败，换一条线路试试。');
    });
    return;
  }

  video.src = url;
  video.addEventListener('error', function () {
    fail(
      isHls && !canNative
        ? '当前浏览器不支持 HLS，且无法加载播放组件。'
        : '这条线路播放失败，换一条线路试试。'
    );
  });
})();

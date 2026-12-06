package com.starveil.feature.player

import android.content.Context
import android.net.Uri
import android.os.SystemClock
import android.view.TextureView
import androidx.media3.common.AudioAttributes
import androidx.media3.common.C
import androidx.media3.common.MediaItem
import androidx.media3.common.PlaybackException
import androidx.media3.common.Player
import androidx.media3.common.util.UnstableApi
import androidx.media3.datasource.DataSource
import androidx.media3.datasource.HttpDataSource
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.exoplayer.hls.HlsMediaSource
import androidx.media3.exoplayer.source.MediaSource
import androidx.media3.exoplayer.source.MergingMediaSource
import androidx.media3.exoplayer.source.ProgressiveMediaSource
import java.lang.ref.WeakReference

/**
 * ExoPlayer 薄封装：创建、装载、释放与状态回调，不含任何业务判断。
 *
 * 同时引了 ijk、阿里、系统三套内核（并各自带一份 so），这里只保留 Media3
 * HLS 走 [HlsMediaSource]，mp4/flv 走
 * [ProgressiveMediaSource]。请求头只在命中 issethead 时非空
 * （ParseRules.resolveHeaders），由调用方算好传入。
 *
 * **双流为什么用 [MergingMediaSource] 而不是 `DashMediaSource`**：
 * B 站解析返回的是音视频分离的两条**直链**（`type = "dash"`），但没有 `.mpd` 清单。
 * `DashMediaSource` 会按 MPD 解析，喂直链会抛 "Unsupported manifest"（解析失败），
 * 所以这里把两条 [ProgressiveMediaSource] 交给 [MergingMediaSource] 合并：
 * ExoPlayer 会同时拉两路、共用一条时间轴，seek/倍速只作用在合并后的 source 上。
 * 也因此不需要引入 `media3-exoplayer-dash` 依赖。
 */
@androidx.annotation.OptIn(UnstableApi::class)
class Media3Player(
    context: Context,
    /**
     * 缓冲档位：长剧用 [BufferingProfile.LongForm]（也是默认），
     * 短剧竖屏显式传 [BufferingProfile.ShortForm]。理由见 [BufferingProfile]。
     */
    buffering: BufferingProfile = BufferingProfile.LongForm,
) {

    /** 播放器回调。播放/暂停等业务语义由 ViewModel 决定，这里只报告事实。 */
    interface Listener {
        fun onPlaybackStateChanged(isBuffering: Boolean)
        fun onEnded()
        fun onError(message: String)

        /**
         * 拉流被拒（CDN 返回 403）。CDN 签名地址的 `t` 只有 6 小时有效期，
         * 挂后台过夜回来就是这一路——地址过期，不是资源没了。
         *
         * @return true 表示调用方已经重新拉地址、并会重建 source，本次错误不必落错误态；
         *   false（默认）表示按普通错误处理。
         */
        fun onAuthExpired(): Boolean = false
    }

    private val player: ExoPlayer = ExoPlayer.Builder(context.applicationContext)
        // 四个缓冲门槛按内容形态分档，取值与理由见 [BufferingProfile]：
        // 长剧要 50 秒预读顶网络抖动，短剧竖屏按一集裁小换堆内存。
        .setLoadControl(buffering.newLoadControl())
        .build()
    private val frames = Media3FrameState(player, DEFAULT_VIDEO_ASPECT_RATIO)

    /** 交给 Media3 ContentFrame 绑定输出；播放控制仍由本类的业务方法管理。 */
    val mediaPlayer: Player get() = player
    private var endedFramePositionMs: Long? = null

    private var listener: Listener? = null

    var isFloating: Boolean = false

    /** 上一次装载的地址：后台回来时用它重建媒体源（Surface 与解码器已被系统回收）。 */
    private var lastUrl: String? = null
    private var lastHeaders: Map<String, String> = emptyMap()
    private var lastAudioUrl: String? = null

    val currentUrl: String? get() = lastUrl
    val currentHeaders: Map<String, String> get() = lastHeaders
    val currentAudioUrl: String? get() = lastAudioUrl

    private var suppressBufferingUntilMs = 0L

    /** 是否停在错误态；后台掐断、切网、切集失败都会置位。 */
    private var errored = false

    /**
     * 用户想不想播。
     *
     * 之前 `prepare` 里硬写 `playWhenReady = true`：退后台被暂停后，正在缓冲的那次 prepare
     * 一完成就把声音放了回来（桌面还在响）。现在播放意图存这里，prepare 按它决定播不播。
     */
    private var desiredPlay = true

    /** 播放器是否处于错误态，恢复时据此决定要不要重建 source。 */
    val hasError: Boolean get() = errored

    /**
     * 已释放：释放之后到达的任何播放指令都是空操作。
     *
     * 目的地页与 feed 的清理顺序不固定（组合的 onDispose、交接归还、页面退场回调），
     * 这里挡住第二次 release 与释放后才到的 pause/seek，避免访问已释放播放器。
     */
    private var released = false

    /**
     * 当前视频的真实宽高比，用来自己算画面矩形。
     *
     * 不让 `PlayerView` 内部去居中：它的 `AspectRatioFrameLayout` 和我们的容器各算一套，
     * 一旦容器与窗口不完全重合，就会出现"上下左留黑、右边贴边"这种偏心。
     * 把比例拿出来，由 Compose 画一个 [androidx.compose.foundation.layout.aspectRatio]
     * 的 SurfaceView 并居中——矩形是我们自己的，锚点也是我们自己的。
     */
    val videoAspectRatio: Float get() = frames.aspectRatio

    /** 旧集帧只作合法过渡；新集首帧由带媒体身份的 Media3 渲染事件确认。 */
    internal val hasRenderedFrame: Boolean get() = frames.hasRenderedFrame
    internal val hasRenderedCurrentFrame: Boolean get() = frames.hasRenderedCurrentFrame

    private val mediaListener = object : Player.Listener {
        override fun onPlaybackStateChanged(playbackState: Int) {
            val isBuffering = playbackState == Player.STATE_BUFFERING
            val suppressionActive = SystemClock.elapsedRealtime() < suppressBufferingUntilMs
            if (!isBuffering || !suppressionActive) {
                listener?.onPlaybackStateChanged(isBuffering)
            }
            // 缓冲只在进入时留一条：bufferedPosition 有没有往前走，是区分"网慢"与"卡死"的口径
            if (playbackState == Player.STATE_BUFFERING) {
                PlayerLog.warn {
                    "buffering pos=${player.currentPosition} buffered=${player.bufferedPosition}"
                }
            }
            if (playbackState == Player.STATE_ENDED) listener?.onEnded()
            // STATE_READY = 第一条流已经到位，可以出画面：它就是"点了要等多久"的终点
            if (playbackState == Player.STATE_READY) recordStartup()
        }

        override fun onPlayerError(error: PlaybackException) {
            errored = true
            // 403 多半是签名地址过期（`t` 六小时滚动）：先问状态层要不要重拉一次地址。
            // 它返回 true 说明新地址已排上，此时不该再挂错误覆盖层；返回 false
            // （重试用尽 / 地址是真坏）才走原来的错误处理。
            if (isHttpForbidden(error) && listener?.onAuthExpired() == true) return
            listener?.onError(error.errorCodeName)
        }
    }

    init {
        player.addListener(mediaListener)
        // 音频焦点 + 耳机拔出：不设属性时 ExoPlayer 默认 handleAudioFocus = false，
        // 来电/导航播报/别的 App 出声时它不会让路，声音会和对方叠在一起；
        // 拔耳机也因为没开 becoming-noisy 而继续从外放漏出来。
        player.setAudioAttributes(
            AudioAttributes.Builder()
                .setUsage(C.USAGE_MEDIA)
                .setContentType(C.AUDIO_CONTENT_TYPE_MOVIE)
                .build(),
            /* handleAudioFocus = */ true,
        )
        // media3 里"耳机拔出/蓝牙断开"就是这个开关（系统 becoming noisy 广播）
        player.setHandleAudioBecomingNoisy(true)
        PlayerInstances.onCreate()
    }

    internal fun clearListener(expected: Listener) {
        if (listener === expected) listener = null
    }

    /** 当前播放位置；拖动进度条与 30 秒上报都读它。 */
    val currentPositionMs: Long get() = endedFramePositionMs ?: player.currentPosition

    /** 时长。未知时 Media3 返回 C.TIME_UNSET（负数），这里收敛成 0。 */
    val durationMs: Long get() = player.duration.coerceAtLeast(0L)

    fun setListener(value: Listener?) {
        listener = value
    }

    private var inlineTextureViewRef: WeakReference<TextureView>? = null

    /** 注册详情页内嵌播放器的 TextureView，以便小窗接回时无缝切换视频输出。 */
    fun registerInlineTextureView(view: TextureView) {
        inlineTextureViewRef = WeakReference(view)
    }

    /** 悬浮窗接回详情页时无缝切换视频输出，避免黑屏与重新等待首帧缓冲。 */
    fun restoreInlineTextureView(): Boolean {
        val view = inlineTextureViewRef?.get()?.takeIf { it.isAvailable } ?: return false
        suppressBufferingUntilMs = SystemClock.elapsedRealtime() + BUFFERING_SUPPRESSION_MS
        player.setVideoTextureView(view)
        return true
    }

    /** 抑制换面或小窗接回瞬间的缓冲转圈，避免已在播的流闪现加载指示器。 */
    fun suppressBuffering(durationMs: Long = BUFFERING_SUPPRESSION_MS) {
        suppressBufferingUntilMs = SystemClock.elapsedRealtime() + durationMs
    }

    /** 是否已经就绪且正在承载该地址的流。若已就绪，无需重复加载媒体源导致进度丢失。 */
    fun isPreparedFor(url: String, audioUrl: String? = null): Boolean =
        !released && lastUrl == url && lastAudioUrl == audioUrl && !errored && player.playbackState != Player.STATE_IDLE

    /**
     * 装载新地址。重复调用会替换媒体源，用于换线路/换集/试看拦截后复播。
     *
     * [audioUrl] 非空时按双流处理（B 站音视频分离）；为空走原来的单源路径，
     * 其它四家平台不受影响。两个地址相同则当作单流，避免重复合并同一路。
     *
     * 带 `Referer` 的线路（解析站下发的防盗链流）还要换 UA，原因见 [userAgentFor]。
     */
    fun prepare(url: String, headers: Map<String, String>, audioUrl: String? = null) {
        if (released) return
        if (isPreparedFor(url, audioUrl)) {
            player.playWhenReady = desiredPlay
            return
        }
        lastUrl = url
        lastHeaders = headers
        lastAudioUrl = audioUrl
        errored = false
        endedFramePositionMs = null
        // 起播计时起点：只在 prepare 时归零，seek/播放中不重复计时
        prepareStartedAt = SystemClock.elapsedRealtime()
        frames.beginSource()
        // 播放 HTTP 层：连接复用 + 磁盘缓存，细节见 [VideoHttp]
        // 红果加密片源：先异步预热（材料 + moov 头部），open() 时多半已经就绪
        videoHttp.prefetch(url, headers)
        val dataSource = videoHttp.dataSource(headers, userAgentFor(headers))
        val videoSource = buildSource(url, dataSource)
        val source = if (audioUrl.isNullOrBlank() || audioUrl == url) {
            videoSource
        } else {
            MergingMediaSource(true, true, videoSource, buildSource(audioUrl, dataSource))
        }
        // 换源只换媒体项，不 new 播放器：先停掉当前源让 Media3 归还上一套硬件解码器，
        // 清空队列后再挂新 source。短剧页曾因"每部剧一个播放器"把解码器堆到 839 个
        // （OOM 在 MediaCodec.getBuffer），这条路径是唯一允许换源的地方。
        player.stop()
        player.clearMediaItems()
        player.setMediaSource(source)
        // 换源后显式回到默认位置（0）：新 source 的位置语义由我们定，不靠 ExoPlayer 的隐式行为；
        // 断点续播由上层在起播前 seek 一次（PlayerSeekEffect），这里不掺和。
        player.seekToDefaultPosition()
        player.prepare()
        player.playWhenReady = desiredPlay
    }

    /**
     * 用上一次的地址重建媒体源并停在 [positionMs]。
     *
     * 后台回来时 Surface 和硬件解码器都可能已被回收，Media3 有时停在错误态不再自愈；
     * 重建 source 是最省事、且不改播放语义的恢复方式。重建后保持暂停，
     * 播不播交给状态机（[PlayerUiState.isPlaying]）。
     */
    fun recoverIfNeeded(positionMs: Long) {
        // 错误态交给调用方重新解析，这里只处理"source 掉了"（IDLE）
        val url = lastUrl ?: return
        if (released || player.playbackState != Player.STATE_IDLE) return
        prepare(url, lastHeaders, lastAudioUrl)
        player.playWhenReady = desiredPlay
        player.seekTo(positionMs.coerceAtLeast(0L))
    }


    /**
     * 命中防盗链（带 `Referer`）时要替换的 UA；返回 null 表示沿用 Media3 默认 UA。
     *
     * B 站 `playurl` 是按 `platform=pc` 签发的，CDN 同时校验 Referer 与 UA：
     * UA 里只要带 `Android`（Media3 默认的 `ExoPlayerLib/1.9.1 (Linux;Android 16;…)` 也算），
     * 即使 Referer 正确也一律 403。同一地址实测：桌面 UA 206、Android UA 403。
     *
     * 所以带 Referer 且片源没显式配 `User-Agent` 时统一伪装成桌面 Chrome；
     * 没有 Referer 的普通直链保持 Media3 默认 UA，其它四家平台行为不变。
     */
    private fun userAgentFor(headers: Map<String, String>): String? {
        val hasReferer = headers.keys.any { it.equals(HEADER_REFERER, ignoreCase = true) }
        val hasUserAgent = headers.keys.any { it.equals(HEADER_USER_AGENT, ignoreCase = true) }
        return if (hasReferer && !hasUserAgent) DESKTOP_BROWSER_UA else null
    }

    /**
     * 按地址后缀选 source：HLS 走 [HlsMediaSource]，其余按 progressive 处理。
     *
     * 进播放器前统一把 http 升到 https：芒果等 CDN 会下发明文地址，而 App 的网络安全策略
     * 禁止明文（AGENTS.md 安全基线，不允许 usesCleartextTraffic），播放器直接抛
     * `CLEARTEXT communication not permitted`，UI 上表现成「线路连不上」，用户无从判断。
     * 同一台 CDN 的 TLS 实测可用，升级后大多数能正常播。
     */
    private fun buildSource(url: String, dataSource: DataSource.Factory): MediaSource {
        val secureUrl = url.toSecureScheme()
        val item = MediaItem.Builder().setUri(Uri.parse(secureUrl)).setMediaId(frames.mediaId).build()
        return if (isHls(secureUrl)) {
            HlsMediaSource.Factory(dataSource)
                // 关闭 chunkless 准备：资源站 m3u8 常带去广告拼接与不规范编码声明，避免跨分片反复抖动缓冲
                .setAllowChunklessPreparation(false)
                .createMediaSource(item)
        } else {
            ProgressiveMediaSource.Factory(dataSource).createMediaSource(item)
        }
    }

    fun seekTo(positionMs: Long) {
        if (released) return
        endedFramePositionMs = null
        frames.output.acknowledgeSeek()
        player.seekTo(positionMs)
    }




    fun setSpeed(speed: Float) {
        if (released) return
        player.setPlaybackSpeed(speed)
    }

    fun play() {
        if (released) return
        desiredPlay = true
        player.playWhenReady = true
    }

    fun pause() {
        if (released) return
        desiredPlay = false
        player.playWhenReady = false
    }

    /**
     * 停播并归还硬件解码器，但**保留**播放器实例与媒体项。
     *
     * 广告整屏盖住播放面时用这个而不是 [release]：回来时 [prepare] 重新挂同一条地址即可，
     * 不必重建播放器、不必重走 `ExoPlayer.Builder` 的线程与音频焦点配置。
     */
    fun stop() {
        if (released) return
        player.stop()
    }

    fun release() {
        if (released) return
        released = true
        listener = null
        // 预取协程与缓存客户端一起收：进程里留一条后台下载没有意义
        videoHttp.release()
        frames.release()
        player.removeListener(mediaListener)
        player.release()
        PlayerInstances.onRelease()
    }

    /** 起播计时起点；0 表示当前没有在等起播。 */
    private var prepareStartedAt = 0L

    /**
     * 记一次 `prepare → STATE_READY`。
     *
     * 这是"点了一下要等多久"的唯一口径：短剧竖滑时每次切集都会产生一条样本，
     * 用 P50/P90 看体验比平均值可信。
     */
    private fun recordStartup() {
        val started = prepareStartedAt
        if (started <= 0L) return
        prepareStartedAt = 0L
        PlayerStartupStats.record(SystemClock.elapsedRealtime() - started)
    }

    /** HLS 判定：带鉴权参数的地址以 `?` 结尾段，所以先截断再比后缀。 */
    private fun isHls(url: String): Boolean =
        url.substringBefore('?').endsWith(HLS_SUFFIX, ignoreCase = true)

    /**
     * http → https；https、file、asset 等其它协议原样返回。
     *
     * 只换协议头，不动路径与查询串：CDN 的签名都算在 query 里，改其它部分会让签名失效。
     */
    private fun String.toSecureScheme(): String =
        if (startsWith(HTTP_PREFIX, ignoreCase = true)) {
            HTTPS_PREFIX + substring(HTTP_PREFIX.length)
        } else {
            this
        }

    /**
     * 沿异常链找 CDN 的 403。
     *
     * 状态码只有 [HttpDataSource.InvalidResponseCodeException] 这一层带着，而 Media3 会把上游
     * 的 IOException 包进 [PlaybackException] 的 cause 里（HLS 还可能再套一层 Loader 异常），
     * 所以逐层往下看，但限深——真正的死循环风险是 cause 自引用，不在这里赌。
     */
    private fun isHttpForbidden(error: PlaybackException): Boolean {
        var cause: Throwable? = error.cause
        var depth = 0
        while (cause != null && depth < CAUSE_CHAIN_DEPTH) {
            if (cause is HttpDataSource.InvalidResponseCodeException) {
                return cause.responseCode == HTTP_FORBIDDEN
            }
            cause = cause.cause
            depth += 1
        }
        return false
    }


    /**
     *
     * 具体的连接池、磁盘缓存与预取策略都在 [VideoHttp] 里，播放器只负责用它取数据源。
     */
    private val videoHttp = VideoHttp(context)

    /** 预取某一集：切集前把清单与首片落到磁盘缓存，切过去时少一次往返。 */
    fun prefetch(url: String?, headers: Map<String, String>) = videoHttp.prefetch(url, headers)

    private companion object {
        const val HLS_SUFFIX = ".m3u8"
        /** 明文协议头：换成 https 时只替换这一段，路径与 query 里的签名原样保留。 */
        const val HTTP_PREFIX = "http://"
        const val HTTPS_PREFIX = "https://"

        /** CDN 拒绝访问。签名地址过了 `t` 的 6 小时 TTL 就是这个状态码。 */
        const val HTTP_FORBIDDEN = 403

        /** 找状态码时最多往下翻几层 cause：Media3 正常最多套两层。 */
        const val CAUSE_CHAIN_DEPTH = 4

        /** 换 Surface 时短暂抑制上报缓冲（给解码器 800ms 平滑切换画面，不弹加载圈）。 */
        private const val BUFFERING_SUPPRESSION_MS = 800L
        const val DEFAULT_VIDEO_ASPECT_RATIO = 16f / 9f

        /** 防盗链线路用的请求头键名；片源配置与解析站下发都按这个写法匹配（大小写不敏感）。 */
        const val HEADER_REFERER = "Referer"
        const val HEADER_USER_AGENT = "User-Agent"

        /** 桌面 Chrome 的 UA：B 站 CDN 只认非 Android 的 UA，见 [userAgentFor]。 */
        const val DESKTOP_BROWSER_UA =
            "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 " +
                "(KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"
    }
}

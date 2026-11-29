package com.starveil.feature.player

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.starveil.core.model.DanmuTarget
import com.starveil.core.model.PlaybackMachine
import com.starveil.core.model.PlaybackPhase
import com.starveil.core.model.ParseRules
import com.starveil.core.model.PlaybackSession
import com.starveil.core.model.PlayStream
import com.starveil.core.model.TrySeeAccess
import com.starveil.core.model.Vod
import kotlin.math.abs
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.receiveAsFlow
import kotlinx.coroutines.launch

private const val MILLIS_PER_SECOND = 1_000L

/** 位置落库步长（秒）：太密费流量，太疏丢进度。 */
private const val PROGRESS_SAVE_STEP_SEC = 5

/**
 * 播放页状态持有者。
 *
 * 唯一可变来源是 [session]；线路下标、失败集合、待回集合全部在 [PlaybackSession] 里，
 * 所有迁移经 [PlaybackMachine]。
 *
 * 分工：
 * - 用户操作 → 状态迁移：`PlayerUiHost.kt` 的扩展函数（本类只转接）；
 * - 换线 / 试看闸门 / 运行时错误：[PlaybackSessionOps]；
 * - 弹幕：[PlayerDanmuDispatcher]。
 */
class PlayerViewModel(
    vod: Vod,
    internal val deps: PlayerDeps,
    initialSourceIndex: Int = 0,
    initialEpisodeIndex: Int = 0,
    /** 断点续播的起播位置（毫秒）；0 表示从头。只作用于首次起播。 */
    internal val resumePositionMs: Long = 0L,
) : ViewModel(), PlayerUiHost {

    /**
     * 当前影片详情。**可变**：付费墙打开时服务端把这一集的地址置空，解锁后重取的那份
     * 才带真实地址（见 [reloadDetailAfterUnlock]），起播读的就是这里。
     */
    override var vod: Vod = vod

    internal val scope: CoroutineScope = deps.scope ?: viewModelScope
    internal val reporter = ProgressReporter(deps.clock, deps.progressSink, scope)

    override var trySeeAccess: TrySeeAccess = deps.trySeeAccess
    override var trySeeSeconds: Int = deps.trySeeSeconds

    private var session: PlaybackSession = initialSessionOf(vod, initialSourceIndex, initialEpisodeIndex)
    /** 上一次已知播放位置：切页回来时引擎重建，用它把进度条直接放在断点上而不是 0。 */
    internal var lastKnownPositionMs = 0L
    internal var timeoutJob: Job? = null
    internal var probeJobs: Map<Int, Job> = emptyMap()

    /** 本次进播放页是否已经报过播放计数（见 `onPlaybackStarted`）。 */
    internal var playReported: Boolean = false
    internal var parseGeneration = 0
    /** 上次落库的位置（秒）；换集/重来时重置。 */
    private var lastSavedSec = 0

    /**
     * 签名地址过期后已经重拉过几次地址。
     *
     * 地址真失效（不是过期）时重拉也没用：每次起播（[start]，换集/换线/手动重试都走它）
     * 只给一次机会，用完就按原来的错误态处理。不按"出流成功"清零——某个分片本身一直
     * 403 时会变成 READY→403→重拉→READY 的死循环，那比停在错误态更糟。
     */
    internal var urlRefreshAttempts = 0

    internal val danmuDispatcher = PlayerDanmuDispatcher(
        source = deps.danmuSource,
        scope = scope,
        // nid 用 episodeIndex 原值：服务端 `v1.danmu` 的 nid 也是 0 起索引。
        // 后台列表里显示「源/集 0/215」的那条，对应客户端第 216 集（episodeIndex=215）。
        // 之前误按"1 起集号"加了 1，结果整体偏移一集，反而取不到。
        // sid 传线路主键，不传 session.sourceIndex：多线路同剧时服务端按 sid 精确匹配，
        // 传下标会把弹幕画到别的线路上（字段缺失时 sid=0，与过渡期首条线路同值）。
        videoRef = {
            DanmuTarget(vod.id, sourceOf(vod, session)?.sid ?: session.sourceIndex, session.episodeIndex)
        },
        clock = deps.clock,
        emit = ::sendEvent,
    )

    private val _state = MutableStateFlow(sessionStateOf(vod, session, PlayerUiState()))
    val state: StateFlow<PlayerUiState> = _state.asStateFlow()

    private val _position = MutableStateFlow(0L)

    /**
     * 播放位置（毫秒），独立于 [state]。
     *
     * 播放器每 500ms 报一次位置，写进 UiState 等于整页 2Hz 重组：控制层、覆盖层、
     * 手势层全部跟着重画一遍。这里单独一条流，只有真正读它的叶子（进度条数字、
     * 弹幕层）会刷新——注入方式同 DanmuLayer 的逐帧插值。
     */
    val position: StateFlow<Long> = _position.asStateFlow()

    override var currentPositionMs: Long
        get() = _position.value
        set(value) {
            _position.value = value
        }

    private val _events = Channel<PlayerEvent>(Channel.BUFFERED)
    val events: Flow<PlayerEvent> = _events.receiveAsFlow()

    /** 整集弹幕，DanmuLayer 按播放位置绘制。 */
    val danmu: StateFlow<List<DanmuItem>> = danmuDispatcher.items

    /** 弹幕在途标记：发送键据此禁用，避免连点发出多条。 */
    val danmuSending: StateFlow<Boolean> = danmuDispatcher.sending

    // ---- PlayerUiHost -------------------------------------------------------

    override val uiState: PlayerUiState get() = _state.value

    override fun edit(transform: (PlayerUiState) -> PlayerUiState) {
        _state.value = transform(_state.value)
    }

    override fun emit(event: PlayerEvent) = sendEvent(event)

    override fun restart() = start()

    override fun readSession(): PlaybackSession = session

    override fun writeSession(session: PlaybackSession) {
        this.session = session
    }

    override fun persist(positionMs: Long) {
        val positionSec = (positionMs / MILLIS_PER_SECOND).toInt()
        // 用「与上次落盘位置的绝对差」判断，不能用有符号差：向后拖动后 positionSec 比
        // lastSavedSec 小，差值是负数，永远满足 "< STEP" 而提前 return——进度再也不落盘，
        // 下次进页面断点续播就停在拖动前的位置。
        if (positionSec < 0 || abs(positionSec - lastSavedSec) < PROGRESS_SAVE_STEP_SEC) return
        lastSavedSec = positionSec
        val source = session.sourceIndex
        val episode = session.episodeIndex
        scope.launch {
            deps.progressSink.savePosition(vod.id, source, episode, positionSec, vod.name, vod.poster.orEmpty())
        }
    }

    // ---- 生命周期 -----------------------------------------------------------

    /** 开始（或重新开始）一轮起播。 */
    fun start() {
        parseGeneration += 1
        timeoutJob?.cancel(); cancelProbes()
        reporter.reset()
        danmuDispatcher.reset()
        lastSavedSec = 0
        urlRefreshAttempts = 0
        currentPositionMs = 0L
        // 重来一轮时把 UI 侧的临时态一起清掉：`isBuffering` 不清，`rememberStalled`
        // 会立刻重新判定「线路没有响应」——用户点完重试，那块提示过一会儿又原地冒出来，
        // 看起来就是"点了没反应"。`errorMessage` 同理，旧错误的文案不该带进新一轮。
        edit {
            it.copy(
                durationMs = 0L,
                isPlaying = false,
                isBuffering = false,
                errorMessage = null,
            )
        }
        // 红果解密开关随片源下发，默认关；写进运行时供 DataSource 层读取
        val pi = session.playerInfo
        PlayerLog.warn { PlayerLog.describePlayerInfo("viewModel", pi) }
        pi?.let {
            HongguoRuntime.config = com.starveil.core.hongguo.HongguoConfig.parse(
                if (it.hongguoEnabled) 1 else 0, it.hongguoMatch
            )
        }

        // 付费墙打开时服务端把这一集的地址全置空：探测前先看权限，非免费集直接落解锁态，
        // 否则空地址进引擎只会报"解析失败"，把付费墙说成了故障（见 blockOnPaywall）。
        if (blockOnPaywall()) return
        // 直链还是解析：后台配了这条线路就按配置，没配才按 URL 正则兜底（见 needsParse）
        val vodUrl = playableUrl(vod, session)
        if (!needsParse(vod, session)) {
            session = PlaybackMachine.beginDirect(session, vodUrl)
            // 必须走 onPlaybackStarted：它才把 isPlaying 置 true 并 publish。
            // 只 publish 的话 phase 到了 Playing，isPlaying 还是 false，
            // 播放器拿到的意图是暂停，缓冲完了画面就是不动，得手动点播放。
            onPlaybackStarted(); return
        }
        session = PlaybackMachine.beginParse(session); publish()
        val pending = (session.phase as? PlaybackPhase.Parsing)?.pendingTargets.orEmpty()
        pending.forEach(::launchProbe)
        if (pending.isNotEmpty()) launchTimeout()
    }

    internal var pauseAdHolding = false

    /** 播放器每 500ms 回调一次：先过试看闸门，再记账 + 存位置。 */
    fun onProgress(positionMs: Long, durationMs: Long, isPlaying: Boolean) {
        // seek 还没落地时播放器报的是 0：直接吞掉，否则进度条会先跳回开头再跳回来。
        if (_state.value.pendingSeekMs > 0L) return
        lastKnownPositionMs = positionMs
        val blocked = applyTrySeeGate(
            port = port(),
            actions = actions(),
            positionMs = positionMs,
            trySee = TrySeeConfig(access = trySeeAccess, seconds = trySeeSeconds),
        )
        if (!blocked) {
            reporter.onTick(isPlaying, session.sourceIndex, session.episodeIndex)
            if (isPlaying) persist(positionMs)
        }
        currentPositionMs = positionMs
        edit { it.copy(durationMs = durationMs) }
        danmuDispatcher.onPosition()
    }

    fun onSeekTo(positionMs: Long): Boolean {
        currentPositionMs = positionMs
        lastKnownPositionMs = positionMs
        val isBlocked = session.phase is PlaybackPhase.Blocked || applyTrySeeGate(
            port = port(),
            actions = actions(),
            positionMs = positionMs,
            trySee = TrySeeConfig(access = trySeeAccess, seconds = trySeeSeconds),
        )
        if (!isBlocked) {
            reporter.onSeek()
            persist(positionMs)
        }
        return isBlocked
    }

    fun ensureStarted() { if (session.phase is PlaybackPhase.Idle) start() }

    fun attachActiveStream(url: String, headers: Map<String, String>, isPlaying: Boolean = true) {
        val playingPhase = PlaybackPhase.Playing(url = url, targetIndex = 0, headers = headers)
        session = session.copy(phase = playingPhase)
        edit { it.copy(phase = playingPhase, isPlaying = isPlaying, isBuffering = false, errorMessage = null) }
    }

    fun onPauseAdHold(holding: Boolean) { pauseAdHolding = holding }
    fun onPlayPauseClick() { if (!pauseAdHolding) togglePlay() }
    fun onFullscreenToggle() = toggleFullscreen()
    fun onSpeedSelected(speed: Float) = selectSpeed(speed)
    fun onBufferingChanged(active: Boolean) = reportBuffering(active)
    fun onPlaybackEnded() = onEnded()
    fun onPlaybackError(message: String) { danmuDispatcher.reset(); handlePlaybackError(port(), actions(), message) }
    fun onPlaybackAuthExpired(): Boolean = refreshExpiredUrl()
    fun onEpisodeSelected(episodeIndex: Int) = selectEpisode(episodeIndex)
    fun onSourceSelected(sourceIndex: Int) = selectSource(sourceIndex)
    fun onSwitchLineClick() = switchPlaybackLine(port(), actions())
    fun onRetryClick() = retryPlayback()
    fun onUpgradeClick() = emit(PlayerEvent.RequestUpgrade)
    fun onBuyClick() = emit(PlayerEvent.RequestPurchase)
    fun updateAccess(access: TrySeeAccess, seconds: Int) { if (applyAccess(access, seconds)) reloadDetailAfterUnlock() }
    fun pausePlayback() = (this as PlayerUiHost).pausePlayback()
    fun persistCurrentPosition() = persist(currentPositionMs)
    fun onSeekConsumed() = edit { it.copy(pendingSeekMs = 0L) }
    fun sendDanmu(text: String, colorHex: String = "", type: Int = DanmuItem.TYPE_SCROLL) {
        danmuDispatcher.send(text, currentPositionMs, colorHex, type)
    }

    internal fun port() = PlaybackSessionPort(
        vodName = vod.name,
        read = { session },
        write = { session = it },
    )

    internal fun actions() = PlaybackActions(
        setState = { transform -> edit(transform) },
        emit = ::sendEvent,
        triggers = PlaybackTriggers(
            restart = ::start,
            probe = { index -> launchProbe(index) },
            armTimeout = { launchTimeout() },
            republish = ::publish,
        ),
    )

    internal fun cancelProbes() {
        probeJobs.values.forEach { it.cancel() }
        probeJobs = emptyMap()
    }

    internal fun sendEvent(event: PlayerEvent) {
        _events.trySend(event)
    }

    internal fun publish() {
        _state.value = sessionStateOf(vod, session, _state.value)
        (session.phase as? PlaybackPhase.Playing)?.danmuUrl?.let(danmuDispatcher::ensureOfficial)
    }
}

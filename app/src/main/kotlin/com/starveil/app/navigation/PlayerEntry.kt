package com.starveil.app.navigation

import android.graphics.Rect
import kotlin.math.roundToInt
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.produceState
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.layout.boundsInWindow
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.platform.LocalContext
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.starveil.app.AppContainer
import com.starveil.app.ads.RewardRequestContext
import com.starveil.app.floating.FloatingPlaceholder
import com.starveil.app.floating.FloatingPlayerManager
import com.starveil.app.floating.FloatingSession
import com.starveil.app.floating.FloatingSessionTracker
import com.starveil.core.common.AppError
import com.starveil.core.common.AppResult
import com.starveil.core.common.ad.AdSlot
import com.starveil.core.designsystem.LocalIsPipMode
import com.starveil.core.designsystem.LocalLoginPrompt
import com.starveil.core.designsystem.LoginReason
import com.starveil.core.designsystem.component.LocalRewardAd
import com.starveil.core.model.Vod
import com.starveil.feature.player.PlayerEvent
import com.starveil.feature.player.PlayerRoute
import com.starveil.feature.player.UnlockOptions
import com.starveil.feature.player.unlockOptions
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.lifecycle.compose.LifecycleResumeEffect
import kotlinx.coroutines.launch
import com.starveil.feature.player.PlayerViewModel
import com.starveil.app.navigation.LocalEnterPip

/**
 * 独立播放页装配：先取详情，再交给 [rememberGate] / [rememberPlayerViewModel]。
 *
 * 详情页的内嵌播放器（[InlineDetailPlayer]）复用同一套闸门与 VM 构建逻辑，
 * 差别只在渲染形态：这里铺满整屏，那里是 16:9 半屏。
 *
 * @param unlockSignal 支付页单集买断成功时写回的一次性信号（见 [EpisodeUnlockSignal]）；
 *   详情页内嵌播放器有自己的入口（`InlineDetailPlayer`），不从本函数传
 */
@Composable
fun PlayerEntry(
    container: AppContainer,
    vodId: Int,
    sourceIndex: Int,
    episodeIndex: Int,
    modifier: Modifier = Modifier,
    onEvent: (PlayerEvent) -> Unit = {},
    onPurchase: (vodId: Int, episodeNumber: Int, sourceIndex: Int, sid: Int) -> Unit =
        { _, _, _, _ -> },
    onFullscreenChange: (Boolean) -> Unit = {},
    unlockSignal: EpisodeUnlockSignal = EpisodeUnlockSignal.NONE,
) {
    // 详情 + 断点一起取：从观看记录进来时按服务端进度续播（同源同集才续）
    val loaded by produceState<Pair<AppResult<Vod>, Long>?>(initialValue = null, vodId) {
        val detail = container.vodRepository.detail(vodId)
        // 精确断点：v1.vod/videoProgress（cuican_vlog），不是最近 10 条的列表
        val stored = (container.playbackRepository.progressOf(vodId) as? AppResult.Success)?.value
        val sameEpisode = stored != null &&
            stored.sourceIndex == sourceIndex &&
            stored.episodeIndex == episodeIndex &&
            stored.resumable
        value = detail to if (sameEpisode) stored.positionSec * MILLIS_PER_SECOND else 0L
    }

    when (val current = loaded?.first) {
        null -> PlayerMessage(modifier, loading = true, message = "")
        is AppResult.Failure -> PlayerMessage(
            modifier = modifier,
            loading = false,
            message = current.error.displayMessage(),
        )

        is AppResult.Success -> PlayerReady(
            container = container,
            request = PlayerRequest(
                vod = current.value,
                sourceIndex = sourceIndex,
                episodeIndex = episodeIndex,
                resumeMs = loaded?.second ?: 0L,
            ),
            callbacks = PlayerCallbacks(
                onEvent = onEvent,
                onPurchase = onPurchase,
                onFullscreenChange = onFullscreenChange,
            ),
            modifier = modifier,
            unlockSignal = unlockSignal,
        )
    }
}

/** 秒 → 毫秒。 */
private const val MILLIS_PER_SECOND = 1_000L

/** 播放页回调：事件与购买。同样是为了参数个数上限。 */
private data class PlayerCallbacks(
    val onEvent: (PlayerEvent) -> Unit,
    val onPurchase: (vodId: Int, episodeNumber: Int, sourceIndex: Int, sid: Int) -> Unit,
    val onFullscreenChange: (Boolean) -> Unit,
)

@Composable
private fun PlayerReady(
    container: AppContainer,
    request: PlayerRequest,
    callbacks: PlayerCallbacks,
    modifier: Modifier,
    unlockSignal: EpisodeUnlockSignal = EpisodeUnlockSignal.NONE,
) {
    when (val load = rememberGate(container, request)) {
        GateLoad.Loading -> PlayerMessage(modifier, loading = true, message = "")
        is GateLoad.Ready -> PlayerLoaded(
            container = container,
            load = load,
            callbacks = callbacks,
            modifier = modifier,
            unlockSignal = unlockSignal,
        )
    }
}

/**
 * 回到前台时重查一次试看闸门。
 *
 * 第一次 resume 用的是构造期已经查过的结果，不重复请求；之后每次 resume（支付页返回、
 * 从后台切回来）都查一次并用 [PlayerViewModel.updateAccess] 推给播放器。
 */
@Composable
private fun RecheckGateOnResume(
    container: AppContainer,
    request: PlayerRequest,
    viewModel: PlayerViewModel,
) {
    val scope = rememberCoroutineScope()
    var resumedOnce by remember { mutableStateOf(false) }
    LifecycleResumeEffect(Unit, viewModel) {
        if (resumedOnce) {
            scope.launch {
                // 播放器内换过集时，要按"现在这一集"查，不能拿进入页面时的集号
                val current = viewModel.state.value
                val result = container.accessRepository.checkTrySee(
                    vodId = request.vod.id,
                    episodeNumber = episodeNumberOf(request.vod, current.sourceIndex, current.episodeIndex),
                    sourceIndex = current.sourceIndex,
                )
                (result as? AppResult.Success)?.value?.let { gate ->
                    viewModel.updateAccess(gate.access, gate.trySeeSeconds)
                }
            }
        } else {
            resumedOnce = true
        }
        onPauseOrDispose { }
    }
}

@Composable
private fun PlayerLoaded(
    container: AppContainer,
    load: GateLoad.Ready,
    callbacks: PlayerCallbacks,
    modifier: Modifier,
    unlockSignal: EpisodeUnlockSignal = EpisodeUnlockSignal.NONE,
) {
    val viewModel = rememberPlayerViewModel(container, load)
    val state by viewModel.state.collectAsStateWithLifecycle()
    val isPip = LocalIsPipMode.current
    val updatePipState = LocalPipStateUpdater.current
    val request = load.request
    val context = LocalContext.current
    // 独立播放页一进来就是全屏（横屏）：从观看记录直接点进播放时，竖屏只露一条画面，
    // 观感像"点错了页面"。内嵌在详情页的半屏播放器不走这里。
    LaunchedEffect(viewModel) { viewModel.onFullscreenToggle() }
    DisposableEffect(Unit) {
        onDispose {
            updatePipState(null, false)
        }
    }
    LaunchedEffect(state.isPlaying) {
        if (!isPip) {
            updatePipState(null, state.isPlaying)
        }
    }
    // 从支付页/积分买断回来时重查试看权限：构造期注入的 gate 已经过期了，
    // 不重查的话用户付了钱还停在"本集需单独购买"。
    RecheckGateOnResume(container = container, request = request, viewModel = viewModel)
    val refreshGate = rememberGateRefresh(container, request, viewModel)
    // 支付页买断回来（上一页 savedStateHandle 写了"本集已解锁"）：重查一次闸门。
    // 触发逻辑与详情页内嵌播放器共用 EpisodeUnlockReload，刷新口径就是上面那个 refreshGate
    EpisodeUnlockReload(unlockSignal, refreshGate)
    // 广告与悬浮会话都归 PlayerLoadedHost：那里才有播放器 engine，
    // 在这里再取一次会拿到两个实例（共享池按调用方归还，重复取＝重复占）。
    PlayerLoadedHost(
        load = load,
        viewModel = viewModel,
        deps = PlayerHostDeps(container = container, callbacks = callbacks),
        modifier = modifier,
    )
}

/** 播放页宿主的依赖包：容器与回调总是一起往下传，收成一个参数免得构造器超限。 */
private data class PlayerHostDeps(
    val container: AppContainer,
    val callbacks: PlayerCallbacks,
)

@Composable
private fun PlayerLoadedHost(
    load: GateLoad.Ready,
    viewModel: PlayerViewModel,
    deps: PlayerHostDeps,
    modifier: Modifier,
) {
    val container = deps.container
    val callbacks = deps.callbacks
    val isFloatingThis = FloatingPlayerManager.isFloating &&
        FloatingPlayerManager.currentSession?.vodId == load.request.vod.id
    val context = LocalContext.current
    val enterPip = LocalEnterPip.current
    val adScope = rememberCoroutineScope()
    val showRewardAd = LocalRewardAd.current
    val gateAd = rememberLoginGate(container, LocalLoginPrompt.current, LoginReason.PLAY)
    val refreshGate = rememberGateRefresh(container, load.request, viewModel)
    val engine = remember { container.acquireSharedPlayer() }
    val isPip = LocalIsPipMode.current
    val updatePipState = LocalPipStateUpdater.current

    if (isFloatingThis) {
        FloatingPlaceholder(
            title = load.request.vod.name,
            modifier = modifier.fillMaxSize(),
            onResumeClick = { FloatingPlayerManager.dismiss(stopPlayback = false) },
        )
    } else {
        PlayerRoute(
            engine = engine,
            onPipClick = {
                context.applyPlayerFullscreen(false)
                enterPip()
            },
            viewModel = viewModel,
            modifier = modifier
                .fillMaxSize()
                .onGloballyPositioned { coordinates ->
                    if (!isPip) {
                        val bounds = coordinates.boundsInWindow()
                        if (bounds.width > 0 && bounds.height > 0) {
                            updatePipState(
                                Rect(
                                    bounds.left.roundToInt(),
                                    bounds.top.roundToInt(),
                                    bounds.right.roundToInt(),
                                    bounds.bottom.roundToInt(),
                                ),
                                viewModel.state.value.isPlaying,
                            )
                        }
                    }
                },
            cast = container.castRepository,
            unlock = load.gate?.unlockOptions(container.adGateway.isReady(AdSlot.REWARD))
                ?: UnlockOptions(),
            onWatchAd = {
                val current = viewModel.state.value
                val episode = episodeNumberOf(load.request.vod, current.sourceIndex, current.episodeIndex)
                gateAd {
                    RewardRequestContext.begin(container.sessionSnapshot()?.userId, load.request.vod.id, episode)
                    showRewardAd {
                        RewardRequestContext.clear()
                        adScope.launch { refreshGate() }
                    }
                }
            },
            onEvent = { event ->
                if (event is PlayerEvent.RequestPurchase) {
                    callbacks.onPurchase(
                        load.request.vod.id,
                        load.request.episodeNumber,
                        load.request.sourceIndex,
                        sourceSidOf(load.request.vod, load.request.sourceIndex),
                    )
                } else {
                    callbacks.onEvent(event)
                }
            },
            onFullscreenChange = { fullscreen -> context.applyPlayerFullscreen(fullscreen) },
        )
    }
}

@Composable
private fun PlayerMessage(modifier: Modifier, loading: Boolean, message: String) {
    Box(modifier = modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
        if (loading) {
            CircularProgressIndicator()
        } else {
            Text(text = message)
        }
    }
}

private fun AppError.displayMessage(): String = when (this) {
    is AppError.Network -> "网络异常，无法加载影片"
    is AppError.Business -> message.ifBlank { "影片不可用" }
    is AppError.Http -> "服务异常（$code）"
    is AppError.Serialization -> "数据解析失败"
    is AppError.Unknown -> "未知错误"
}

package com.starveil.app.navigation

import android.content.Context
import android.content.res.Configuration
import android.graphics.Rect
import kotlin.math.roundToInt
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.layout.LayoutCoordinates
import androidx.compose.ui.layout.boundsInWindow
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.adamglin.PhosphorIcons
import com.adamglin.phosphoricons.Fill
import com.adamglin.phosphoricons.fill.Play
import com.starveil.app.AppContainer
import com.starveil.app.ads.RewardRequestContext
import com.starveil.app.floating.FloatingPlaceholder
import com.starveil.app.floating.FloatingPlayerManager
import com.starveil.app.floating.FloatingSession
import com.starveil.app.floating.FloatingSessionTracker
import com.starveil.core.common.ad.AdSlot
import com.starveil.core.designsystem.LoginPrompt
import com.starveil.core.designsystem.LocalLoginPrompt
import com.starveil.core.designsystem.LoginReason
import com.starveil.core.designsystem.component.LocalRewardAd
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.IconSize
import com.starveil.core.designsystem.token.Spacing
import com.starveil.core.model.PlaybackPhase
import com.starveil.core.model.Vod
import com.starveil.feature.player.PlayerEvent
import com.starveil.feature.player.Media3Player
import com.starveil.feature.player.PlayerRoute
import com.starveil.feature.player.UnlockOptions
import com.starveil.feature.player.rememberSettledFullscreen
import com.starveil.feature.player.unlockOptions
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.lifecycle.compose.LifecycleResumeEffect
import com.starveil.feature.player.PlayerViewModel
import kotlinx.coroutines.launch
import kotlinx.coroutines.delay
import com.starveil.core.common.AppResult

/** 半屏播放器比例，与详情页头图一致（`DetailHero` 的 HERO_ASPECT）。 */
private const val PLAYER_ASPECT_RATIO = 16f / 9f

/** 未起播时压在海报上的遮罩浓度：压暗到能看清播放键，又不至于看不出是海报。 */
private const val POSTER_SCRIM_ALPHA = 0.35f

data class InlinePlayRequest(
    val sourceIndex: Int,
    val episodeIndex: Int,
    /** 断点续播位置（毫秒）；0 表示从头。 */
    val resumeMs: Long = 0L,
)

/** 内嵌播放器的回调集合。 */
class InlinePlayerCallbacks(
    val onStart: () -> Unit = {},
    val onPurchase: (vodId: Int, episodeNumber: Int, sourceIndex: Int, sid: Int) -> Unit = { _, _, _, _ -> },
    val onUpgrade: () -> Unit = {},
    val onFullscreenChange: (Boolean) -> Unit = {},
    val onEpisodeChanged: (Int) -> Unit = {},
)

private class InlinePlayerStage(
    val load: GateLoad.Ready,
    val engine: Media3Player,
)

/** 详情页内嵌的半屏播放器（优酷式「详情 + 播放器」）。 */
@Composable
fun InlineDetailPlayer(
    container: AppContainer,
    vod: Vod,
    request: InlinePlayRequest?,
    modifier: Modifier = Modifier,
    callbacks: InlinePlayerCallbacks = InlinePlayerCallbacks(),
    unlockSignal: EpisodeUnlockSignal = EpisodeUnlockSignal.NONE,
) {
    if (request == null) {
        InlinePoster(modifier = modifier, onPlay = callbacks.onStart)
    } else {
        InlinePlayback(
            container = container,
            request = PlayerRequest(
                vod = vod,
                sourceIndex = request.sourceIndex,
                episodeIndex = request.episodeIndex,
                resumeMs = request.resumeMs,
            ),
            modifier = modifier,
            callbacks = callbacks,
            unlockSignal = unlockSignal,
        )
    }
}

/** 起播前的海报层：海报由详情页画，这里只压一层遮罩和播放键。 */
@Composable
private fun InlinePoster(modifier: Modifier, onPlay: () -> Unit) {
    Box(
        modifier = modifier
            .fillMaxWidth()
            .aspectRatio(PLAYER_ASPECT_RATIO)
            .clickable(onClick = onPlay)
            .background(MaterialTheme.colorScheme.scrim.copy(alpha = POSTER_SCRIM_ALPHA)),
        contentAlignment = Alignment.Center,
    ) {
        Box(
            modifier = Modifier
                .size(Spacing.xxl * 2)
                .background(MaterialTheme.colorScheme.primary, CircleShape),
            contentAlignment = Alignment.Center,
        ) {
            Icon(
                imageVector = PhosphorIcons.Fill.Play,
                contentDescription = "播放",
                tint = MaterialTheme.colorScheme.onPrimary,
                modifier = Modifier.size(IconSize.lg),
            )
        }
    }
}

/** 闸门在飞时的占位：与播放器同尺寸，避免加载完成瞬间页面跳动。 */
@Composable
private fun InlineLoading(modifier: Modifier) {
    Box(
        modifier = modifier
            .fillMaxWidth()
            .aspectRatio(PLAYER_ASPECT_RATIO)
            .background(starveilExtraColors.scrimStrong),
        contentAlignment = Alignment.Center,
    ) {
        CircularProgressIndicator()
    }
}

@Composable
private fun InlinePlayback(
    container: AppContainer,
    request: PlayerRequest,
    modifier: Modifier,
    callbacks: InlinePlayerCallbacks,
    unlockSignal: EpisodeUnlockSignal = EpisodeUnlockSignal.NONE,
) {
    val context = LocalContext.current
    // 复用 AppContainer 共享预热播放器，通过 prepare 换源避免重新创建实例耗时。
    val engine = remember { container.acquireSharedPlayer() }
    // 只停不销毁：留给下一次进详情页；共享实例的释放归 AppContainer。小窗正在播放时不停止
    DisposableEffect(engine) {
        onDispose {
            if (!FloatingPlayerManager.isFloating) {
                engine.stop()
            }
        }
    }
    when (val load = rememberGate(container, request)) {
        GateLoad.Loading -> InlineLoading(modifier)
        is GateLoad.Ready -> InlinePlayerRoute(
            container = container,
            stage = InlinePlayerStage(load = load, engine = engine),
            modifier = modifier,
            callbacks = callbacks,
            unlockSignal = unlockSignal,
        )
    }
}

/** 详情页内嵌播放器：回到前台时重查试看闸门（与播放页同一口径，第一次不重复请求）。 */
@Composable
private fun RecheckInlineGateOnResume(
    container: AppContainer,
    request: PlayerRequest,
    viewModel: PlayerViewModel,
) {
    val scope = rememberCoroutineScope()
    var resumedOnce by remember { mutableStateOf(false) }
    LifecycleResumeEffect(Unit, viewModel) {
        if (resumedOnce) {
            scope.launch {
                // 同上：按当前播放的这一集查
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
private fun InlinePlayerRoute(
    container: AppContainer,
    stage: InlinePlayerStage,
    modifier: Modifier,
    callbacks: InlinePlayerCallbacks,
    unlockSignal: EpisodeUnlockSignal = EpisodeUnlockSignal.NONE,
) {
    val load = stage.load
    val engine = stage.engine
    val viewModel = rememberPlayerViewModel(container, load)
    syncActiveStreamIfPrepared(engine, viewModel, load)
    val state by viewModel.state.collectAsStateWithLifecycle()
    // 播放器内换集（选集弹层）只改会话，不动 request；购买要按「当前这一集」下单
    val current by rememberUpdatedState(state)
    DisposableEffect(load.request.vod.id, current.sourceIndex, current.episodeIndex) {
        val session = FloatingSession(
            vodId = load.request.vod.id,
            title = load.request.vod.name,
            cover = load.request.vod.poster ?: "",
            sourceIndex = current.sourceIndex,
            episodeIndex = current.episodeIndex,
            engine = engine,
            gate = load.gate,
        )
        FloatingSessionTracker.currentSession = session
        onDispose {
            clearSessionIfOwned(load.request.vod.id)
        }
    }

    InlineHandoffEffect(engine, load.request.vod.id)

    val context = LocalContext.current
    val isLandscape = LocalConfiguration.current.orientation == Configuration.ORIENTATION_LANDSCAPE
    val settledFullscreen = rememberSettledFullscreen(state.isFullscreen, isLandscape)
    val fillStage = settledFullscreen && isLandscape
    val shape = inlineStageModifier(fillStage)
    val loginPrompt = LocalLoginPrompt.current
    val reportBounds = LocalPlayerBoundsReporter.current
    LaunchedEffect(fillStage) { callbacks.onFullscreenChange(fillStage) }
    DisposableEffect(Unit) {
        onDispose {
            context.applyPlayerFullscreen(false)
            callbacks.onFullscreenChange(false)
            reportBounds.report(null, false)
        }
    }
    LaunchedEffect(state.episodeIndex) { callbacks.onEpisodeChanged(state.episodeIndex) }
    RecheckInlineGateOnResume(container = container, request = load.request, viewModel = viewModel)
    val refreshGate = rememberGateRefresh(container, load.request, viewModel)
    EpisodeUnlockReload(unlockSignal, refreshGate)
    Box(
        modifier = modifier
            .then(shape)
            .onGloballyPositioned { notifyPlayerBounds(it, state.isPlaying, reportBounds) },
    ) {
        InlinePlayerHost(
            stage = stage,
            viewModel = viewModel,
            callbacks = callbacks,
            container = container,
        )
    }
}

@Composable
private fun InlinePlayerHost(
    stage: InlinePlayerStage,
    viewModel: PlayerViewModel,
    callbacks: InlinePlayerCallbacks,
    container: AppContainer,
) {
    // 状态自己订阅：多一个 current 参数就撞上 detekt 的 5 参数上限，
    // 而它本来就是同一个 VM 的 StateFlow，在这里取和在上层取完全等价。
    val current by viewModel.state.collectAsStateWithLifecycle()
    val isFloatingThis = FloatingPlayerManager.isFloating &&
        FloatingPlayerManager.currentSession?.vodId == stage.load.request.vod.id
    val context = LocalContext.current
    val enterPip = LocalEnterPip.current
    val loginPrompt = LocalLoginPrompt.current
    val adScope = rememberCoroutineScope()
    val showRewardAd = LocalRewardAd.current
    val gateAd = rememberLoginGate(container, loginPrompt, LoginReason.PLAY)
    val refreshGate = rememberGateRefresh(container, stage.load.request, viewModel)

    Box(modifier = Modifier.fillMaxSize()) {
        PlayerRoute(
            onPipClick = {
                val s = FloatingSession(
                    vodId = stage.load.request.vod.id,
                    title = stage.load.request.vod.name,
                    cover = stage.load.request.vod.poster ?: "",
                    sourceIndex = current.sourceIndex,
                    episodeIndex = current.episodeIndex,
                    engine = stage.engine,
                    gate = stage.load.gate,
                )
                FloatingSessionTracker.currentSession = s
                if (current.isFullscreen) {
                    viewModel.onFullscreenToggle()
                    context.applyPlayerFullscreen(false)
                }
                enterPip()
            },
            viewModel = viewModel,
            modifier = Modifier.fillMaxSize(),
            engine = stage.engine,
            cast = container.castRepository,
            unlock = stage.load.gate?.unlockOptions(container.adGateway.isReady(AdSlot.REWARD))
                ?: UnlockOptions(),
            onWatchAd = {
                val episode = episodeNumberOf(stage.load.request.vod, current.sourceIndex, current.episodeIndex)
                gateAd {
                    val uid = container.sessionSnapshot()?.userId
                    RewardRequestContext.begin(uid, stage.load.request.vod.id, episode)
                    showRewardAd {
                        RewardRequestContext.clear()
                        adScope.launch { refreshGate() }
                    }
                }
            },
            onEvent = { event ->
                if (event is PlayerEvent.RequestPurchase) {
                    callbacks.onPurchase(
                        stage.load.request.vod.id,
                        episodeNumberOf(stage.load.request.vod, current.sourceIndex, current.episodeIndex),
                        current.sourceIndex,
                        sourceSidOf(stage.load.request.vod, current.sourceIndex),
                    )
                } else {
                    dispatchInlineEvent(event, callbacks, context, loginPrompt)
                }
            },
            onFullscreenChange = { fullscreen -> context.applyPlayerFullscreen(fullscreen) },
        )
        if (isFloatingThis && !FloatingPlayerManager.isReturningToDetail) {
            FloatingPlaceholder(
                title = stage.load.request.vod.name,
                poster = stage.load.request.vod.poster,
                modifier = Modifier.fillMaxSize(),
                onResumeClick = {
                    // 先让小窗缩回去、窗口真正摘掉，再把输出接回页面：
                    // 反过来做会让小窗与内嵌播放器同时抢一张 SurfaceTexture。
                    stage.engine.suppressBuffering(1200L)
                    FloatingPlayerManager.dismissAnimated {
                        stage.engine.restoreInlineTextureView()
                    }
                },
            )
        }
    }
}

@Composable
private fun InlineHandoffEffect(engine: Media3Player, vodId: Int) {
    LaunchedEffect(engine, FloatingPlayerManager.isReturningToDetail) {
        if (!FloatingPlayerManager.isReturningToDetail) return@LaunchedEffect
        // 标记必须无条件清掉：它只服务"这一次接回"。若返回后进的不是那条详情页
        // （或会话已换片），留着 true 会让会话永远不被清理、详情页一直显示"正在小窗播放"。
        val sameVod = FloatingSessionTracker.currentSession?.vodId == vodId
        FloatingPlayerManager.isReturningToDetail = false
        if (!sameVod) return@LaunchedEffect
        engine.suppressBuffering(2000L)
        engine.restoreInlineTextureView()
        FloatingPlayerManager.dismiss(stopPlayback = false)
    }
}



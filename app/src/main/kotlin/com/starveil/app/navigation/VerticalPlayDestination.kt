package com.starveil.app.navigation

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.consumeWindowInsets
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.setValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.compose.ui.platform.LocalView
import androidx.lifecycle.viewmodel.compose.LocalViewModelStoreOwner
import androidx.navigation.NavGraphBuilder
import androidx.navigation.NamedNavArgument
import androidx.navigation.NavHostController
import androidx.navigation.NavType
import androidx.navigation.NavBackStackEntry
import androidx.navigation.compose.composable
import androidx.navigation.compose.currentBackStackEntryAsState
import androidx.navigation.navArgument
import com.starveil.app.AppContainer
import com.starveil.app.ads.RewardRequestContext
import com.starveil.core.common.AppResult
import com.starveil.core.model.TrySeeAccess
import com.starveil.core.model.TrySeeGate
import com.starveil.feature.pay.PAY_MODE_EPISODE
import com.starveil.feature.pay.payRoute
import com.starveil.feature.player.ARG_EPISODE_NUMBER
import com.starveil.feature.player.ARG_VOD_ID
import com.starveil.feature.player.FIRST_EPISODE_NUMBER
import com.starveil.feature.player.ARG_VERTICAL_RESUME_MS
import com.starveil.feature.player.VerticalPlayOptions
import com.starveil.feature.player.VERTICAL_PLAY_ROUTE_PATTERN
import com.starveil.feature.player.VerticalPlayRoute
import com.starveil.feature.player.VerticalPlayViewModel
import com.starveil.feature.player.ShortPlayFeedPlayback
import com.starveil.feature.player.VerticalPlayUiState
import com.starveil.feature.player.verticalPlayEpisode
import com.starveil.feature.player.verticalPlayRoute
import com.starveil.feature.player.VERTICAL_ACTION_COMMENT
import com.starveil.core.common.ad.AdSlot
import com.starveil.core.designsystem.component.LocalRewardAd
import com.starveil.core.designsystem.LocalLoginPrompt
import com.starveil.core.designsystem.LoginReason
import com.starveil.feature.player.UnlockOptions
import com.starveil.feature.player.unlockOptions

/** 一个 ViewModelStore 只放一个竖屏播放实例：切剧换数据，不换实例。 */
private const val VERTICAL_PLAY_VIEW_MODEL_KEY = "vertical-play"

/** 短剧全集目的地：按当前集重新查询权限，返回仍回到推荐信息流。 */
internal fun NavGraphBuilder.verticalPlayDestination(
    nav: NavHostController,
    container: AppContainer,
) {
    composable(
        route = VERTICAL_PLAY_ROUTE_PATTERN,
        arguments = verticalPlayArguments(),
    ) { entry ->
        val args = entry.arguments
        val vodId = args?.getInt(ARG_VOD_ID) ?: 0
        val loggedIn = LocalLoggedIn.current
        val loginPrompt = LocalLoginPrompt.current
        val lease = remember(entry) { shortPlayHandoffLease(entry, nav.previousBackStackEntry, vodId) }
        val handoff = lease.handoff
        val currentEntry by nav.currentBackStackEntryAsState()
        val request = VerticalPlayRequest(
            vodId = vodId,
            episodeNumber = verticalPlayEpisode(args?.getInt(ARG_EPISODE_NUMBER)),
            onBack = {
                lease.finish()
                nav.popBackStack()
            },
            onUpgrade = { access, episodeNumber ->
                // 未登录原地弹登录组件：先跳付费页再被退回会看到一次页面位移
                if (loggedIn) {
                    nav.navigate(payRouteFor(access, vodId, episodeNumber))
                } else {
                    loginPrompt.show(LoginReason.GENERAL)
                }
            },

            resumeMs = args?.getLong(ARG_VERTICAL_RESUME_MS)?.coerceAtLeast(0L) ?: 0L,
        )
        // 比导航宿主更近；播放器内部选集/推荐面板的 BackHandler 仍优先关闭面板。
        BackHandler(enabled = handoff != null && currentEntry?.id == entry.id) { request.onBack() }
        VerticalPlayEntry(container = container, nav = nav, request = request, handoff = handoff)
    }
}

/**
 * 竖屏播放页的导航参数表。
 *
 * 抽出来是给 [verticalPlayDestination] 减行：那边正好压在 detekt 的 40 行门槛上，
 * 参数表又只是静态声明，留在函数体里挤占的是路由逻辑的空间。
 */
private fun verticalPlayArguments(): List<NamedNavArgument> = listOf(
    navArgument(ARG_VOD_ID) { type = NavType.IntType },
    navArgument(ARG_EPISODE_NUMBER) {
        type = NavType.IntType
        defaultValue = FIRST_EPISODE_NUMBER
    },
    navArgument(ARG_VERTICAL_RESUME_MS) {
        type = NavType.LongType
        defaultValue = 0L
    },
)

/** 试看到点的出口：VIP 走会员下单页，单集付费带上网址参数，与横屏播放页同一条映射。 */
internal fun payRouteFor(access: TrySeeAccess, vodId: Int, episodeNumber: Int): String =
    if (access == TrySeeAccess.NEED_VIP) {
        payRoute()
    } else {
        payRoute(
            mode = PAY_MODE_EPISODE,
            vodId = vodId,
            episodeNumber = episodeNumber,
            // 单集购买只认 vod_id + 集号，sid/sourceIndex 后端都不收；短剧多线路时这里不猜。
            sourceIndex = 0,
        )
    }

/** 路由参数收成一个对象：`VerticalPlayEntry` 的参数就不会随交互增加而变长。 */
internal data class VerticalPlayRequest(
    val vodId: Int,
    val episodeNumber: Int,
    val onBack: () -> Unit,
    val onUpgrade: (TrySeeAccess, Int) -> Unit,
    val resumeMs: Long = 0L,
    val options: VerticalPlayOptions = VerticalPlayOptions(),
    val origin: NavBackStackEntry? = null,
    val inlineMode: ShortPlayInlineMode? = null,
    val initialMetadata: com.starveil.core.model.ShortPlay? = null,
)

@Composable
internal fun VerticalPlayEntry(
    container: AppContainer,
    nav: NavHostController,
    request: VerticalPlayRequest,
    modifier: Modifier = Modifier,
    handoff: ShortPlayHandoff? = null,
    /** 整个 feed 共用的那一台播放器；非空表示这是信息流里的一屏。 */
    feedPlayback: ShortPlayFeedPlayback? = null,
    /** 本屏是否画视频：feed 里只有画面归属的那一页为真，其余页只铺自己的封面。 */
    hostsVideo: Boolean = true,
) {
    val showRewardAd = LocalRewardAd.current
    var gateRefresh by remember { mutableIntStateOf(0) }
    // 评论抽屉是目的地内的本地弹层：打开它不导航、不重建播放器，视频照常播。
    var showComments by rememberSaveable(request.vodId) { mutableStateOf(false) }
    val viewModel = rememberVerticalPlayViewModel(container, request, handoff)
    // 整个短剧页只有一个 VM（key 固定），切剧走 load(vodId) 原地换数据：以前每部刷过的剧
    // 各建一个实例塞进 origin entry 的 ViewModelStore，整页出栈前一个都回收不了。
    DisposableEffect(viewModel, request.vodId) { onDispose { viewModel.onLeaving(request.vodId) } }
    // 旧 observer 只归还跨 destination 的 handoff，绝不能结束原地 inline session。
    if (request.inlineMode == null) request.origin?.let { ObserveShortPlayPreview(it, viewModel, nav) }
    val playbackToken = handoff?.token ?: viewModel.defaultPlaybackToken
    val ownsPlayback = viewModel.ownsPlayback(playbackToken)
    val isActive = request.options.active && ownsPlayback
    val state by viewModel.state.collectAsStateWithLifecycle()
    val interactions = rememberShortPlayInteractions(
        container, request.vodId, state.title, active = isActive,
    )
    val recommendations = rememberShortPlayRecommendations(
        container = container,
        vodId = request.vodId,
        typeId = state.typeId,
        prefetch = isActive,
    )
    val gateRequest = request.accessRequest(state, gateRefresh, isActive)
    val gate = rememberShortPlayGate(container, viewModel, gateRequest, playbackToken)
    val dockOffset = LocalAppContentPadding.current.calculateBottomPadding()
    val options = request.contentOptions(
        interactions = interactions,
        recommendations = recommendations,
        nav = nav,
        onComment = { showComments = true },
    ).copy(
        active = isActive && gate is AppResult.Success,
        accessPending = isActive && gate == null,
        seriesDockOffset = dockOffset,
        onOpenSeries = { episode, position ->
            request.openSeries(viewModel, playbackToken, episode, position)
        },
    )
    val contentPadding = PaddingValues(bottom = dockOffset)
    val drawsVideo = pageDrawsVideo(hostsVideo, feedPlayback, state, request.vodId)
    Box(modifier.fillMaxSize()) {
        VerticalPlayRoute(
            viewModel = viewModel,
            onBack = request.onBack,
            onUpgrade = request.onUpgrade,
            modifier = Modifier.padding(contentPadding).consumeWindowInsets(contentPadding),
            unlock = container.shortPlayUnlockOptions(gate),
            playbackToken = playbackToken,
            options = options,
            feedPlayback = feedPlayback,
            hostsVideo = drawsVideo,
            onWatchAd = {
                RewardRequestContext.begin(
                    container.sessionSnapshot()?.userId, request.vodId, gateRequest.episodeNumber,
                )
                showRewardAd {
                    RewardRequestContext.clear()
                    gateRefresh += 1
                }
            },
        )
        if (shouldShowShortPlayNotice(state, isActive)) {
            ShortPlayGateNotice(gate) { gateRefresh += 1 }
        }
        // 半屏评论抽屉压在播放器之上；关闭它只是把这个分支从组合里拿掉，播放器不受影响。
        if (showComments) {
            ShortPlayCommentSheet(
                container = container,
                vodId = request.vodId,
                onDismiss = { showComments = false },
            )
        }
    }
}

/**
 * 这一屏画不画画面。
 *
 * feed 里每一屏共用同一个 ViewModel，所以"这一屏是不是画面归属那一页"之外还要确认装箱的
 * 就是这一屏的剧：刚落页那一瞬间 state 还是上一部剧的，先挂新面只会露一块没有任何帧的空纹理。
 */
private fun pageDrawsVideo(
    requested: Boolean,
    feedPlayback: ShortPlayFeedPlayback?,
    state: VerticalPlayUiState,
    vodId: Int,
): Boolean = requested && (feedPlayback == null || state.vodId == vodId)

@Composable
private fun rememberVerticalPlayViewModel(
    container: AppContainer,
    request: VerticalPlayRequest,
    handoff: ShortPlayHandoff?,
): VerticalPlayViewModel {
    // lease 已持有真正 origin 的实例；配置重建后不能再访问旧 entry 的 ViewModelStore。
    if (handoff != null) return handoff.viewModel
    val deps = remember(container) { container.playerDeps() }
    val origin = request.origin
    val owner = origin ?: checkNotNull(LocalViewModelStoreOwner.current)
    // 一个 store 只留一个实例：feed 里每部刷过的剧各建一个 VM（每部几百集）会把 origin entry
    // 的 ViewModelStore 塞满，整个短剧页出栈前一个都回收不了——这就是短剧页的 OOM。
    val viewModel: VerticalPlayViewModel = viewModel(
        viewModelStoreOwner = owner,
        key = VERTICAL_PLAY_VIEW_MODEL_KEY,
        factory = VerticalPlayViewModel.factory(
            vodId = request.vodId,
            vodRepository = container.vodRepository,
            deps = deps,
            episodeNumber = request.episodeNumber,
            resumeMs = request.resumeMs,
            initialMetadata = request.initialMetadata,
        ),
    )
    // 换剧 = 原地换数据。只让落页那一屏驱动：手势期间的邻居页只做滑动，滑回来不会把
    // 已装好的剧换掉；同一个 id 重复调用在 load() 里直接返回，不会重复拉详情。
    LaunchedEffect(viewModel, request.vodId, request.options.active, request.options.prepare) {
        // prepare：滑到一半就先换数据（标题/集数/剧集列表），播放仍由 active 决定。
        if (request.options.active || request.options.prepare) {
            viewModel.load(request.vodId, request.episodeNumber, request.resumeMs, request.initialMetadata)
        }
    }
    return viewModel
}

private fun VerticalPlayRequest.contentOptions(
    interactions: ShortPlayInteractions,
    recommendations: ShortPlayRecommendations,
    nav: NavHostController,
    onComment: () -> Unit,
): VerticalPlayOptions = options.copy(
    // 「评论」是本目的地自己的弹层，其余动作（收藏 / 分享）仍归 ShortPlayInteractions。
    onAction = { label -> if (label == VERTICAL_ACTION_COMMENT) onComment() else interactions.onAction(label) },
    isFavorite = interactions.isFavorite,
    pendingAction = interactions.pendingAction,
    recommendations = recommendations.items,
    recommendationsLoading = recommendations.loading,
    recommendationsError = recommendations.error,
    onRecommendationsOpen = recommendations.ensureLoaded,
    onRecommendationsRetry = recommendations.reload,
    onRecommendationClick = { id -> nav.navigate(verticalPlayRoute(id, FIRST_EPISODE_NUMBER)) },
)

private fun VerticalPlayRequest.openSeries(
    viewModel: VerticalPlayViewModel,
    playbackToken: Any,
    episode: Int,
    position: Long,
) {
    if (!viewModel.ownsPlayback(playbackToken)) return
    val inline = inlineMode
    if (inline != null) {
        if (inline.isCurrent()) inline.store.open(vodId, episode, viewModel, inline.pinPlayback)
        return
    }
    val origin = this.origin
    val canOpen = origin == null || beginShortPlayHandoff(origin, vodId, viewModel, episode)
    if (canOpen) options.onOpenSeries(episode, position)
}

private fun VerticalPlayRequest.accessRequest(
    state: VerticalPlayUiState,
    refresh: Int,
    active: Boolean,
): ShortPlayAccess = ShortPlayAccess(
    vodId, state.current?.number ?: episodeNumber, refresh,
    active = active && state.current != null,
)

private fun shouldShowShortPlayNotice(state: VerticalPlayUiState, active: Boolean): Boolean {
    val hasContent = !state.isLoading && state.episodes.isNotEmpty()
    return active && hasContent
}

private fun AppContainer.shortPlayUnlockOptions(result: AppResult<TrySeeGate>?): UnlockOptions {
    val gate = (result as? AppResult.Success)?.value
    return gate?.unlockOptions(adGateway.isReady(AdSlot.REWARD)) ?: UnlockOptions()
}

/**
 * 短剧常亮由单一应用宿主管理；交接时旧目的地退出不能清掉新页的常亮请求。
 * 使用宿主 View 的公开能力，不让两个目的地争用同一个 Window flag。
 */
@Composable
internal fun KeepScreenOn(enabled: Boolean) {
    val view = LocalView.current
    DisposableEffect(view, enabled) {
        val previous = view.keepScreenOn
        view.keepScreenOn = enabled
        onDispose { view.keepScreenOn = previous }
    }
}

package com.starveil.app.navigation

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.navigation.NavGraphBuilder
import androidx.navigation.NavHostController
import androidx.navigation.NavType
import androidx.navigation.compose.composable
import androidx.navigation.navArgument
import com.starveil.app.AppContainer
import com.starveil.core.common.AppResult
import com.starveil.feature.detail.ARG_EPISODE_INDEX
import com.starveil.feature.detail.ARG_SOURCE_INDEX
import com.starveil.feature.detail.ARG_VOD_ID
import com.starveil.feature.detail.DETAIL_INDEX_UNSET
import com.starveil.feature.detail.DETAIL_ROUTE_PATTERN
import com.starveil.feature.detail.DetailDeps
import com.starveil.feature.detail.DetailRoute
import com.starveil.feature.detail.DetailUiState
import com.starveil.feature.detail.DetailViewModel
import com.starveil.feature.detail.detailRoute
import com.starveil.app.floating.FloatingPlayerManager
import com.starveil.app.floating.FloatingSession
import com.starveil.app.floating.FloatingSessionTracker
import com.starveil.feature.pay.PAY_MODE_EPISODE
import com.starveil.feature.pay.payRoute
import com.starveil.core.designsystem.token.Motion
import com.starveil.core.designsystem.LocalLoginPrompt
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/** 起播位置未设置：头图位置保持海报。 */
private const val NOT_STARTED = -1

/** 秒 → 毫秒。 */
private const val MILLIS_PER_SECOND = 1_000L

/**
 * 详情页（优酷式：详情与播放器同页）。
 *
 * 页面在 `:feature:detail`，播放器在 `:feature:player`，两者不能互相依赖
 * （AGENTS.md 第 1 节），所以"内嵌播放器"只能在 :app 里组合：
 * `DetailRoute` 的头图插槽塞 [InlineDetailPlayer]，起播请求由本文件持有。
 *
 * 点「播放」/ 选集不跳独立播放路由；`playerRoute` 保留给深链与播放页入口。
 * 竖屏短剧走 `:feature:shortplay` 的 `VerticalPlay*`，与这里完全两套。
 */
internal fun NavGraphBuilder.detailDestination(nav: NavHostController, container: AppContainer) {
    composable(
        route = DETAIL_ROUTE_PATTERN,
        arguments = listOf(
            navArgument(ARG_VOD_ID) { type = NavType.IntType },
            navArgument(ARG_SOURCE_INDEX) {
                type = NavType.IntType
                defaultValue = DETAIL_INDEX_UNSET
            },
            navArgument(ARG_EPISODE_INDEX) {
                type = NavType.IntType
                defaultValue = DETAIL_INDEX_UNSET
            },
        ),
        // 详情页是首页点进去的主流程：走 push 转场（右推入 / 右退出），
        // 不再是整站默认的纯淡入，否则从首页点进来会像硬切
        enterTransition = { pushEnter() },
        exitTransition = { pushExit() },
        popEnterTransition = { pushPopEnter() },
        popExitTransition = { pushPopExit() },
    ) { entry ->
        // 单集买断的结果读的是**详情页自己的这条 entry**：支付页是从本页内嵌播放器推上去的，
        // 它返回时写回的"上一页"就是这条 NavBackStackEntry（内嵌播放器没有独立目的地的 entry，
        // 它只是详情页头图插槽）。写与读必须落在同一个 savedStateHandle 上才收得到。
        val unlockSignal = rememberEpisodeUnlockSignal(entry.savedStateHandle)
        DetailEntry(
            nav = nav,
            container = container,
            vodId = entry.arguments?.getInt(ARG_VOD_ID) ?: 0,
            initialSource = entry.arguments?.getInt(ARG_SOURCE_INDEX) ?: DETAIL_INDEX_UNSET,
            initialEpisode = entry.arguments?.getInt(ARG_EPISODE_INDEX) ?: DETAIL_INDEX_UNSET,
            unlockSignal = unlockSignal,
        )
    }
}

/** 目的地正文。抽出来是为了让 [detailDestination] 保持一屏能读完（detekt LongMethod）。 */
@Composable
private fun DetailEntry(
    nav: NavHostController,
    container: AppContainer,
    vodId: Int,
    // 起播位置由路由参数决定，缺省时与调用点用同一个哨兵值；给默认值也让这个
    // 函数满足 detekt 的参数上限（detekt.yml 里 ignoreDefaultParameters: true）。
    initialSource: Int = DETAIL_INDEX_UNSET,
    initialEpisode: Int = DETAIL_INDEX_UNSET,
    unlockSignal: EpisodeUnlockSignal = EpisodeUnlockSignal.NONE,
) {
    val detailViewModel = rememberDetailViewModel(container, vodId)
    val fullscreenController = LocalFullscreenController.current
    val scope = rememberCoroutineScope()
    // 内嵌播放器的起播位置。放 saveable 里：转屏走的是 configChanges，
    // 但进程回收后重建仍要回到"已经在播"而不是海报。若当前已有该影片的小窗会话，直接继承位置。
    val initialPlay = remember(vodId) { initialPlayIndices(vodId, initialSource, initialEpisode) }
    var playSource by rememberSaveable(vodId) { mutableStateOf(initialPlay.source) }
    var playEpisode by rememberSaveable(vodId) { mutableStateOf(initialPlay.episode) }
    // 断点续播：起播前从服务端进度读回，交给播放器定位一次（小窗接回则继承活动进度）
    var resumeMs by rememberSaveable(vodId) { mutableLongStateOf(initialPlay.resumeMs) }
    // 进详情页是否自动起播：后台「设置 → 基础 → 进详情页自动播放」。
    // 缺配置（老后端）按开启处理，与加这个开关之前的行为一致。
    val autoPlayOnEnter = container.startupRepository.cached()?.detailAutoplay ?: true
    DetailRoute(
        viewModel = detailViewModel,
        onBack = { nav.popBackStack() },
        onPlay = { sourceIndex, episodeIndex ->
            playSource = sourceIndex
            playEpisode = episodeIndex
            resumeMs = 0L
        },
        onRecommendClick = { recommendId -> nav.navigate(detailRoute(recommendId)) },
        heroSlot = {
            // 从观看记录进来：先按记录预选上次那条线路那一集，点播放才命中断点
            // （多源影片尤其需要，否则会跳回第一源第 1 集）
            LaunchedEffect(content.vod.id) {
                if (initialSource >= 0 && initialEpisode >= 0) {
                    detailViewModel.selectSource(initialSource)
                    detailViewModel.selectEpisode(initialEpisode)
                }
            }

            // 起播：手动点播放键与「进页面自动播」走同一条路。
            // 先把断点读回来再起播——播放器 VM 一旦按 resumeMs=0 建好，后面再改 request
            // 也不会重建，续播就永远不生效。
            val startFrom: (Int, Int) -> Unit = { source, episode ->
                scope.launch {
                    resumeMs = resumeMsOf(container, vodId, source, episode)
                    playSource = source
                    playEpisode = episode
                }
            }
            // 切源：正在播就按新源的同一集接着播，不用再点一次集数
            LaunchedEffect(content.sourceIndex) {
                if (playSource != NOT_STARTED && content.sourceIndex != playSource) {
                    resumeMs = 0L
                    playEpisode = content.episodeIndex
                    playSource = content.sourceIndex
                }
            }
            // 进详情页直接起播，不再要求先点海报上的播放键。
            // 试看闸门不受影响：它在探测阶段（GateLoad）判定，自动起播一样会被拦下来。
            var autoStarted by remember(content.vod.id) { mutableStateOf(initialPlay.hasActiveSession) }
            LaunchedEffect(content.vod.id, autoPlayOnEnter) {
                // 关掉自动播时保持"停在海报、点播放键才开始"的老行为
                if (autoStarted || !autoPlayOnEnter) return@LaunchedEffect
                autoStarted = true
                /*
                 * 等 push 转场跑完再起播。
                 *
                 * 起播链路是"读断点 → 建 ExoPlayer → 请求试看闸门 → 解析/探测"，
                 * 其中建实例与状态提交都在主线程；和 300ms 的转场动画抢同一批帧，
                 * 用户看到的就是"进详情页过渡时卡一下"。延迟交给和转场同一个常量，
                 * 转场一结束内容立刻开始加载，不额外多等。
                 */
                delay(Motion.TabSwitchMs.toLong())
                startFrom(content.sourceIndex, content.episodeIndex)
            }
            InlineDetailHero(
                nav = nav,
                container = container,
                state = InlineHeroState(
                    content = content,
                    playSource = playSource,
                    playEpisode = playEpisode,
                    resumeMs = resumeMs,
                ),
                unlockSignal = unlockSignal,
                callbacks = InlineHeroCallbacks(
                    onStart = startFrom,
                    onFullscreenChange = { fullscreen -> fullscreenController.set(fullscreen) },
                    onEpisodeChanged = { index ->
                        // 播放器（含自动下一集）换集 → 详情页选集条与高亮同步
                        playEpisode = index
                        resumeMs = 0L
                        detailViewModel.selectEpisode(index)
                    },
                ),
            )
        },
    )
}

/** 详情页头图区的内嵌播放器；把回调与路由细节留在 :app，detail 只认插槽。 */
private data class InlineHeroState(
    val content: DetailUiState.Content,
    val playSource: Int,
    val playEpisode: Int,
    /** 断点续播位置（毫秒）；0 从头。 */
    val resumeMs: Long = 0L,
)

private data class InlineHeroCallbacks(
    val onStart: (Int, Int) -> Unit,
    val onFullscreenChange: (Boolean) -> Unit,
    /** 播放器内部换集（含自动下一集）时同步详情页的选集高亮。 */
    val onEpisodeChanged: (Int) -> Unit,
)

@Composable
private fun rememberDetailViewModel(container: AppContainer, vodId: Int): DetailViewModel = viewModel(
    factory = DetailViewModel.factory(
        deps = DetailDeps(
            vodRepository = container.vodRepository,
            favoriteRepository = container.favoriteRepository,
            authRepository = container.authRepository,
            commentRepository = container.commentRepository,
        ),
        vodId = vodId,
    ),
)

@Composable
private fun InlineDetailHero(
    nav: NavHostController,
    container: AppContainer,
    state: InlineHeroState,
    callbacks: InlineHeroCallbacks,
    unlockSignal: EpisodeUnlockSignal = EpisodeUnlockSignal.NONE,
) {
    val content = state.content
    val playSource = state.playSource
    val playEpisode = state.playEpisode
    // 付款/开通的登录闸：未登录原地弹登录层，不先跳页（跳了会看到一次位移）
    val loginPrompt = LocalLoginPrompt.current
    // 登录成功后自动续跑同一动作：用户点的是"开通/兑换"，不该登录完再点一次
    val gatePayment = rememberLoginGate(container, loginPrompt)

    InlineDetailPlayer(
        container = container,
        vod = content.vod,
        request = if (playSource == NOT_STARTED) {
            null
        } else {
            InlinePlayRequest(
                sourceIndex = playSource,
                episodeIndex = playEpisode,
                resumeMs = state.resumeMs,
            )
        },
        unlockSignal = unlockSignal,
        callbacks = InlinePlayerCallbacks(
            onStart = { callbacks.onStart(content.sourceIndex, content.episodeIndex) },
            onPurchase = { purchaseVod, episodeNumber, sourceIndex, sid ->
                gatePayment {
                    nav.navigate(
                        payRoute(
                            mode = PAY_MODE_EPISODE,
                            vodId = purchaseVod,
                            // 兑换页要显示片名，不把 id 摆给用户
                            vodName = content.vod.name,
                            // 第二行用来源站的真实条目名（正片 / 英语版 / 第 N 集）
                            episodeTitle = episodeTitleOf(content.vod, sourceIndex, episodeNumber),
                            episodeNumber = episodeNumber,
                            sourceIndex = sourceIndex,
                            sid = sid,
                        ),
                    )
                }
            },
            onUpgrade = {
                gatePayment { nav.navigate(payRoute()) }
            },
            onFullscreenChange = callbacks.onFullscreenChange,
            onEpisodeChanged = callbacks.onEpisodeChanged,
        ),
    )
}

/**
 * 读断点：同一集且可续播才返回位置，否则 0（从头）。
 *
 * 抽成独立函数是为了把 `&&` 与三元判断挪出 [DetailEntry] —— 那里的圈复杂度
 * 已经贴着 detekt 阈值，多几个分支就会红。
 */
private suspend fun resumeMsOf(
    container: AppContainer,
    vodId: Int,
    source: Int,
    episode: Int,
): Long {
    val stored = (container.playbackRepository.progressOf(vodId) as? AppResult.Success)?.value
        ?: return 0L
    val same = stored.sourceIndex == source &&
        stored.episodeIndex == episode &&
        stored.resumable
    return if (same) stored.positionSec * MILLIS_PER_SECOND else 0L
}

private class InitialPlayInfo(
    val source: Int,
    val episode: Int,
    val resumeMs: Long,
    val hasActiveSession: Boolean,
)

private fun isSessionActive(session: FloatingSession?): Boolean {
    if (session == null) return false
    return FloatingPlayerManager.isFloating || FloatingPlayerManager.isReturningToDetail
}

private fun initialPlayIndices(
    vodId: Int,
    initialSource: Int,
    initialEpisode: Int,
): InitialPlayInfo {
    val session = FloatingSessionTracker.currentSession?.takeIf { it.vodId == vodId }
    if (isSessionActive(session) && session != null) {
        return InitialPlayInfo(
            source = session.sourceIndex,
            episode = session.episodeIndex,
            resumeMs = session.engine.currentPositionMs,
            hasActiveSession = true,
        )
    }
    val src = if (initialSource >= 0) initialSource else NOT_STARTED
    val ep = if (initialEpisode >= 0) initialEpisode else 0
    return InitialPlayInfo(src, ep, 0L, false)
}

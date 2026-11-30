package com.starveil.app.navigation

import android.content.Context
import android.content.Intent
import android.net.Uri
import coil3.SingletonImageLoader
import coil3.request.ImageRequest
import coil3.size.Size
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import com.starveil.core.designsystem.LocalMemberEnabled
import com.starveil.core.designsystem.LocalLoginPrompt
import com.starveil.core.designsystem.LoginReason
import androidx.compose.ui.platform.LocalContext
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.navigation.NavGraphBuilder
import androidx.navigation.NamedNavArgument
import androidx.navigation.NavHostController
import androidx.navigation.NavType
import androidx.navigation.compose.composable
import androidx.navigation.navArgument
import com.starveil.app.AppContainer
import com.starveil.app.ads.AdSplashGate
import com.starveil.app.R
import com.starveil.core.common.AppResult
import com.starveil.core.model.Skins
import com.starveil.core.model.Vod
import com.starveil.core.model.RegisterMethod
import com.starveil.core.model.StartupConfig
import com.starveil.feature.user.RegisterMode
import com.starveil.core.model.UserCenterVariant
import com.starveil.feature.assistant.ASSISTANT_ROUTE
import com.starveil.feature.detail.detailRoute
import com.starveil.feature.home.HomeActions
import com.starveil.feature.home.HomeRoute
import com.starveil.feature.home.SearchRoute
import com.starveil.feature.home.SearchViewModel
import com.starveil.feature.home.HomeViewModel
import com.starveil.feature.home.homeViewModelFactory
import com.starveil.feature.home.FILTER_ARG_ORDER
import com.starveil.feature.home.FILTER_ARG_TYPE_ID
import com.starveil.feature.home.FILTER_ROUTE_PATTERN
import com.starveil.feature.home.FilterRoute
import com.starveil.feature.home.FilterViewModel
import com.starveil.feature.home.filterRoute
import com.starveil.feature.live.LIVE_ROUTE
import com.starveil.feature.live.LivePlayerViewModel
import com.starveil.feature.live.LiveRoute
import com.starveil.feature.live.LiveViewModel
import com.starveil.feature.pay.ARG_EPISODE_NUMBER as PAY_ARG_EPISODE
import com.starveil.feature.pay.ARG_PAY_MODE as PAY_ARG_MODE
import com.starveil.feature.pay.ARG_SOURCE_INDEX as PAY_ARG_SOURCE
import com.starveil.feature.pay.ARG_SOURCE_SID as PAY_ARG_SID
import com.starveil.feature.pay.ARG_VOD_NAME as PAY_ARG_VOD_NAME
import com.starveil.feature.pay.ARG_EPISODE_TITLE as PAY_ARG_EPISODE_TITLE


import com.starveil.feature.pay.ARG_VOD_ID as PAY_ARG_VOD
import com.starveil.feature.pay.PAY_MODE_EPISODE
import com.starveil.feature.pay.PAY_ROUTE_PATTERN
import com.starveil.feature.pay.PayScreen
import com.starveil.feature.pay.PayViewModel
import com.starveil.feature.pay.payRoute
import com.starveil.feature.player.ARG_EPISODE_INDEX
import com.starveil.feature.player.ARG_SOURCE_INDEX
import com.starveil.feature.player.ARG_VOD_ID as PLAYER_ARG_VOD_ID
import com.starveil.feature.player.PLAYER_ROUTE_PATTERN
import com.starveil.feature.player.PlayerEvent
import com.starveil.feature.player.playerRoute
import com.starveil.feature.player.verticalPlayRoute
import com.starveil.feature.rank.RANK_ROUTE
import com.starveil.feature.rank.RankRoute
import com.starveil.feature.rank.RankViewModel
import com.starveil.feature.topic.ARG_TOPIC_ID
import com.starveil.feature.topic.TOPIC_DETAIL_ROUTE_PATTERN
import com.starveil.feature.topic.TOPIC_LIST_ROUTE
import com.starveil.feature.topic.TopicDetailScreen
import com.starveil.feature.topic.TopicDetailViewModel
import com.starveil.feature.topic.TopicRoute
import com.starveil.feature.topic.TopicViewModel
import com.starveil.feature.topic.topicDetailRoute
import com.starveil.feature.user.FavoriteScreen
import com.starveil.feature.user.FavoriteViewModel
import com.starveil.feature.user.LoginScreen
import com.starveil.feature.user.LoginViewModel
import com.starveil.feature.user.ProfileScreen
import com.starveil.feature.user.ProfileViewModel
import com.starveil.feature.user.RegisterScreen
import com.starveil.feature.user.RegisterViewModel
import com.starveil.feature.user.ResetPasswordScreen
import com.starveil.feature.user.ResetPasswordViewModel
import com.starveil.feature.user.UserCenterScreen
import com.starveil.feature.user.UserCenterViewModel
import com.starveil.feature.user.UserNavigation
import com.starveil.feature.user.WithdrawScreen
import com.starveil.feature.user.WithdrawViewModel
import com.starveil.feature.user.PointsViewModel
import com.starveil.feature.user.PointsScreen
import com.starveil.feature.user.FeedbackScreen
import com.starveil.feature.user.FeedbackViewModel
import com.starveil.feature.user.HistoryScreen
import com.starveil.feature.user.HistoryViewModel

/** 首页。历史版本首页卡片点进去是详情页，不是直接起播。 */
internal fun NavGraphBuilder.homeDestination(nav: NavHostController, container: AppContainer) {
    homeEntry(nav, container)
    searchEntry(nav, container)
    filterEntry(nav, container)
}

private fun NavGraphBuilder.homeEntry(nav: NavHostController, container: AppContainer) {
    composable(HOME_ROUTE) {
        // 首页是 tab：这一页自己让出 dock 的高度，dock 从页面底边下面露出来。
        TabDockFrame(HOME_ROUTE) {
            val context = LocalContext.current
            val memberEnabled = LocalMemberEnabled.current
            HomeRoute(
                viewModel = homeViewModel(container),
                actions = homeActions(nav, context, memberEnabled, container),
            )
        }
    }
}

private fun NavGraphBuilder.searchEntry(nav: NavHostController, container: AppContainer) {
    // 搜索与其它页面共用整幅横滑，避免整页 alpha 把旧短剧内容混到目标页面。
    composable(
        route = "search",

        enterTransition = { searchEnter() },
        exitTransition = { searchExit() },
        popEnterTransition = { searchPopEnter() },
        popExitTransition = { searchPopExit() },
    ) {
        SearchRoute(
            viewModel = viewModel(
                factory = SearchViewModel.factory(
                    repository = container.vodRepository,
                    historyStore = container.searchHistoryStore,
                    rankRepository = container.rankRepository,
                ),
            ),
            onVodClick = { vod -> nav.openVod(container, vod) },
            onBack = { nav.popBackStack() },
        )
    }
}

private fun NavGraphBuilder.filterEntry(nav: NavHostController, container: AppContainer) {
    composable(
        route = FILTER_ROUTE_PATTERN,
        arguments = filterNavArguments(),
        // 与详情页同一套 push 转场：从首页推进来，返回时向右退出
        enterTransition = { pushEnter() },
        exitTransition = { pushExit() },
        popEnterTransition = { pushPopEnter() },
        popExitTransition = { pushPopExit() },
    ) { entry ->
        val initialTypeId = entry.arguments?.getInt(FILTER_ARG_TYPE_ID) ?: 0
        val initialOrder = entry.arguments?.getString(FILTER_ARG_ORDER).orEmpty()
        FilterRoute(
            viewModel = viewModel(
                factory = FilterViewModel.factory(
                    repository = container.vodRepository,
                    initialTypeId = initialTypeId,
                    initialOrder = initialOrder,
                ),
            ),
            onBack = { nav.popBackStack() },
            onVodClick = { vod -> nav.openVod(container, vod) },
            onSearch = { nav.navigate("search") },
        )
    }
}

/** 首页 ViewModel 的装配点：六个仓库的注入放这里取，`homeDestination` 才不至于超长。 */
@Composable
private fun homeViewModel(container: AppContainer): HomeViewModel {
    val imageContext = LocalContext.current.applicationContext
    return viewModel(
        factory = homeViewModelFactory(
            repository = container.vodRepository,
            startupRepository = container.startupRepository,
            continueWatchingRepository = container.continueWatchingRepository,
            // 首页的专题/直播区块；不给就退回空实现，这两块整片不渲染
            topicRepository = container.topicRepository,
            liveRepository = container.liveRepository,
            onReady = AdSplashGate::markHomeReady,
            // 首屏封面先解好再放行启动屏：进去就是满图，不是一排等着图的卡片
            warmFirstPage = { urls ->
                val loader = SingletonImageLoader.get(imageContext)
                for (url in urls) {
                    loader.execute(
                        ImageRequest.Builder(imageContext)
                            .data(url)
                            .size(FIRST_PAGE_COVER_SIZE)
                            .build(),
                    )
                }
            },
        ),
    )
}

/** 首屏预热的解码尺寸：比三列格子大、比整屏小，命中内存缓存即可。 */
private val FIRST_PAGE_COVER_SIZE = Size(480, 720)

/** 首页对外动作的装配点：页面只上报点击，跳哪一页在这里定。 */
private fun homeActions(
    nav: NavHostController,
    context: Context,
    memberEnabled: Boolean,
    container: AppContainer,
): HomeActions = HomeActions(
    onVodClick = { vod -> nav.openVod(container, vod) },
    onBannerClick = { banner -> nav.openHomeBanner(banner, context) },
    onLinkClick = { link -> nav.openHomeLink(link, context) },
    onTopicClick = { topic -> nav.navigate(topicDetailRoute(topic.id)) },
    onLiveClick = { nav.navigateSingleTop(LIVE_ROUTE) },
    onSearch = { nav.navigate("search") },
    onFilter = { nav.navigate(filterRoute()) },
    onFilterType = { typeId -> nav.navigate(filterRoute(typeId = typeId)) },
    onMore = { target -> nav.openHomeMore(target, container) },
    onShortcut = { shortcut -> nav.openHomeShortcut(shortcut, memberEnabled, context) },
    // 本轮没有可见入口；Lottie 落地后调这个回调即可进来
    onAssistant = { nav.navigateSingleTop(ASSISTANT_ROUTE) },
)

/**
 * 短剧进竖屏播放器，普通影片进详情页。
 *
 * 判定只认后台配的短剧分类 id（`shortplay_type_id` / `shortplay_types`），不看分类名：
 * 短剧内容挂在子分类下（古装仙侠、现代都市…），名字里没有"短剧"三个字，
 * 靠名字判会把它们全送进详情页的 16:9 播放器。
 */
private fun NavHostController.openVod(container: AppContainer, vod: Vod) {
    val shortplayIds = container.startupRepository.cached()?.shortplayTypeIds.orEmpty()
    val isShortPlay = vod.typeId in shortplayIds || vod.isShortPlay
    if (isShortPlay) {
        navigate(verticalPlayRoute(vod.id, SHORT_PLAY_FIRST_EPISODE))
    } else {
        navigate(detailRoute(vod.id))
    }
}

/** 从首页点进短剧从第 1 集起播；看过哪集由竖屏播放器自己按断点接。 */
private const val SHORT_PLAY_FIRST_EPISODE = 1

/** 播放 / 详情 / 支付：三者互相跳转，放在一起注册。 */
internal fun NavGraphBuilder.playerDestinations(
    nav: NavHostController,
    container: AppContainer,
    context: Context,
) {
    playerDestination(nav, container, context)
    verticalPlayDestination(nav, container)
    detailDestination(nav, container)
    payDestination(nav, container, context)
}

private fun NavGraphBuilder.playerDestination(
    nav: NavHostController,
    container: AppContainer,
    context: Context,
) {
    composable(
        route = PLAYER_ROUTE_PATTERN,
        arguments = listOf(
            navArgument(PLAYER_ARG_VOD_ID) { type = NavType.IntType },
            navArgument(ARG_SOURCE_INDEX) { type = NavType.IntType; defaultValue = 0 },
            navArgument(ARG_EPISODE_INDEX) { type = NavType.IntType; defaultValue = 0 },
        ),
    ) { entry ->
        val args = entry.arguments
        val memberEnabled = LocalMemberEnabled.current
        val fullscreenController = LocalFullscreenController.current
        // 未登录发弹幕要弹登录层，由 handlePlayerEvent 统一判（与评论共用 COMMENT 这一档）
        val loginPrompt = LocalLoginPrompt.current
        // 独立播放页固定横屏：观看记录点进来也是横屏；离开页面恢复竖屏。
        DisposableEffect(Unit) {
            context.applyPlayerFullscreen(true)
            onDispose { context.applyPlayerFullscreen(false) }
        }
        PlayerEntry(
            container = container,
            vodId = args?.getInt(PLAYER_ARG_VOD_ID) ?: 0,
            sourceIndex = args?.getInt(ARG_SOURCE_INDEX) ?: 0,
            episodeIndex = args?.getInt(ARG_EPISODE_INDEX) ?: 0,
            // 支付页单集买断成功会写回本页的 savedStateHandle（见 EpisodeUnlockSignal.kt），
            // 播放页收到后重查一次闸门、换新地址起播
            unlockSignal = rememberEpisodeUnlockSignal(entry.savedStateHandle),
            onEvent = { event -> nav.handlePlayerEvent(event, memberEnabled, context, loginPrompt) },
            onPurchase = { vodId, episodeNumber, sourceIndex, sid ->
                nav.navigate(
                    payRoute(
                        mode = PAY_MODE_EPISODE,
                        vodId = vodId,
                        episodeNumber = episodeNumber,
                        sourceIndex = sourceIndex,
                        sid = sid,
                    ),
                )
            },
            onFullscreenChange = { fullscreen -> fullscreenController.set(fullscreen) },
        )
    }
}
/**
 * 支付页的导航参数表。
 *
 * 单集模式要片名与条目名（兑换页不能把 id 摆给用户），会员模式这些参数都不用，
 * 全部可选：缺省即会员模式。
 */
private fun payNavArguments(): List<NamedNavArgument> = listOf(
    navArgument(PAY_ARG_MODE) { type = NavType.StringType; defaultValue = "" },
    navArgument(PAY_ARG_VOD) { type = NavType.IntType; defaultValue = 0 },
    navArgument(PAY_ARG_VOD_NAME) { type = NavType.StringType; defaultValue = "" },
    navArgument(PAY_ARG_EPISODE_TITLE) { type = NavType.StringType; defaultValue = "" },
    navArgument(PAY_ARG_EPISODE) { type = NavType.IntType; defaultValue = 0 },
    navArgument(PAY_ARG_SOURCE) { type = NavType.IntType; defaultValue = 0 },
    navArgument(PAY_ARG_SID) { type = NavType.IntType; defaultValue = 0 },
)

private fun NavGraphBuilder.payDestination(
    nav: NavHostController,
    container: AppContainer,
    context: Context,
) {
    composable(
        route = PAY_ROUTE_PATTERN,
        arguments = payNavArguments(),
    ) { entry ->
        val args = entry.arguments
        // 会员关闭时会员页不可达；单集积分兑换（episode）必须保留
        if (!LocalMemberEnabled.current && args?.getString(PAY_ARG_MODE) != PAY_MODE_EPISODE) {
            LaunchedEffect(Unit) { nav.popBackStack() }
            return@composable
        }
        // 会员购买要账号（历史会员的观看权限不在这里判）：未登录弹登录层并退回
        val guestAllowed = args?.getString(PAY_ARG_MODE) == PAY_MODE_EPISODE
        if (!payLoginAllowed(nav, container, guestAllowed)) return@composable
        val payViewModel: PayViewModel = rememberPayViewModel(nav, container, args)
        // 成功出口与回跳查单：细节都在 EpisodeUnlockSignal 里，这里只挂一次
        PaySuccessExits(nav = nav, viewModel = payViewModel)
        // 会员是独立 tab 页：让出 dock 的高度，dock 才从页面底边露出来。
        // 单集积分兑换是从播放页推进来的二级页，本来就该铺满整屏盖住 dock（route 传 null）。
        val dockRoute = if (guestAllowed) null else PAY_ROUTE_PATTERN
        TabDockFrame(dockRoute) {
            PayScreen(
                viewModel = payViewModel,
                onBack = { nav.popBackStack() },
                onOpenPayment = { url -> context.openPaymentUrl(url) },
            )
        }
    }
}

/** 专题 / 直播 / 榜单。 */
internal fun NavGraphBuilder.catalogDestinations(nav: NavHostController, container: AppContainer) {
    topicDestinations(nav, container)
    shortPlayDestination(nav, container)
    liveDestination(nav, container)
    rankDestination(nav, container)
}

private fun NavGraphBuilder.topicDestinations(nav: NavHostController, container: AppContainer) {
    composable(TOPIC_LIST_ROUTE) {
        TabDockFrame(TOPIC_LIST_ROUTE) {
            TopicRoute(
                viewModel = tabViewModel<TopicViewModel>(
                    nav = nav,
                    factory = TopicViewModel.factory(container.topicRepository),
                ),
                onTopicClick = { topicId -> nav.navigate(topicDetailRoute(topicId)) },
            )
        }
    }
    composable(
        route = TOPIC_DETAIL_ROUTE_PATTERN,
        arguments = listOf(navArgument(ARG_TOPIC_ID) { type = NavType.StringType }),
    ) { entry ->
        val topicId = entry.arguments?.getString(ARG_TOPIC_ID).orEmpty()
        val detailViewModel: TopicDetailViewModel = viewModel(
            key = "topic-$topicId",
            factory = TopicDetailViewModel.factory(container.topicRepository, topicId),
        )
        val state by detailViewModel.state.collectAsStateWithLifecycle()
        TopicDetailScreen(
            state = state,
            onVodClick = { vodId -> nav.navigate(detailRoute(vodId)) },
            onRetry = detailViewModel::retry,
        )
    }
}

private fun NavGraphBuilder.liveDestination(nav: NavHostController, container: AppContainer) {
    composable(LIVE_ROUTE) {
        TabDockFrame(LIVE_ROUTE) {
            LiveRoute(
                // 直播列表是底栏根页面：切走再回来不重拉频道。
                // 播放已改成点开全屏播放器（自带实例），不再需要页面级播放器 ViewModel。
                listViewModel = tabViewModel<LiveViewModel>(
                    nav = nav,
                    factory = LiveViewModel.factory(container.liveRepository),
                ),
            )
        }
    }
}

private fun NavGraphBuilder.rankDestination(nav: NavHostController, container: AppContainer) {
    composable(RANK_ROUTE) {
        TabDockFrame(RANK_ROUTE) {
            RankRoute(
                viewModel = tabViewModel<RankViewModel>(
                    nav = nav,
                    factory = RankViewModel.factory(container.rankRepository),
                ),
                onVodClick = { vodId -> nav.navigate(detailRoute(vodId)) },
            )
        }
    }
}


/**
 * 会员购买要账号：未登录弹登录层并退回上一格，返回 false 表示这次不渲染页面。
 *
 * 抽成函数让 payDestination 留在 detekt 的 40 行阈值内，顺便把"什么算访客"收在一处。
 */
@Composable
private fun payLoginAllowed(
    nav: NavHostController,
    container: AppContainer,
    guestAllowed: Boolean,
): Boolean {
    val session by container.session.collectAsStateWithLifecycle()
    if (guestAllowed || session?.isLoggedIn == true) return true
    val prompt = LocalLoginPrompt.current
    LaunchedEffect(Unit) {
        prompt.show(LoginReason.GENERAL)
        nav.popBackStack()
    }
    return false
}


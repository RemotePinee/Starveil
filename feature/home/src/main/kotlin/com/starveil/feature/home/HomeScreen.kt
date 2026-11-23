package com.starveil.feature.home

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.material3.Button
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.style.TextAlign
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.starveil.core.common.ad.AdPlacement
import com.starveil.core.designsystem.component.AdCreativeCard
import com.starveil.core.designsystem.component.AD_WIDE_RATIO
import com.starveil.core.designsystem.component.LocalAdClick
import com.starveil.core.designsystem.component.LocalAdPlacements
import com.starveil.core.designsystem.component.SkeletonBlock
import com.starveil.core.designsystem.component.StarveilLoadingScreen
import com.starveil.core.designsystem.LocalDockInset
import com.starveil.core.designsystem.LocalSplashCovering
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.AppShape
import com.starveil.core.designsystem.token.Motion
import com.starveil.core.designsystem.token.Spacing
import com.starveil.core.model.HomeModule
import com.starveil.core.model.VodType
import com.starveil.core.model.Vod
import com.starveil.core.model.StartupConfig

/**
 * 首页入口。
 *
 * 页面不再自己加状态栏内边距：`Scaffold` 已经按系统栏留过位置，之前再叠一层
 * `statusBarsPadding()` 导致顶部空出一大块（用户反馈"离状态栏太远"）。
 *
 * 空分类不再整页替换：顶栏和分类行始终保留，用户随时能切回其它分类。
 */
@Composable
fun HomeRoute(
    viewModel: HomeViewModel,
    actions: HomeActions = HomeActions(),
    modifier: Modifier = Modifier,
) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    // 其它分类的封面提前解好：切 Tab 那一刻图就在，不用等网络也不用重新解码
    val posterWidthPx = rememberPosterWidthPx(
        (state as? HomeUiState.Content)?.columns ?: StartupConfig.DEFAULT_HOME_COLUMNS,
    )
    PrefetchHomeCovers(viewModel.warmCovers, posterWidthPx)
    Box(modifier = modifier.fillMaxSize()) {
        HomeScreen(
            state = state,
            actions = actions.copy(
                // 两者语义不同（见 HomeActions 的注释）：错误态重试要落回 Loading 骨架，
                // 下拉刷新只更新内容。接同一个 refresh() 会让「重试」在错误态下毫无反应。
                onRetry = viewModel::retry,
                onRefresh = viewModel::refresh,
                onSelectType = viewModel::selectType,
                // 专题/直播卡片先落到对应 Tab：:app 目前只接了 onShortcut，
                // 给出可用的默认跳转，等接线方补 onTopicClick/onLiveClick 再覆盖。
                onTopicClick = { actions.onShortcut(HomeShortcut.TOPIC) },
                onLiveClick = { actions.onShortcut(HomeShortcut.LIVE) },
            ),
        )
        // 刷新失败等一次性提示：内容不动，只在底部弹一条 Snackbar
        HomeMessageHost(
            messages = viewModel.messages,
            modifier = Modifier.align(Alignment.BottomCenter),
        )
    }
}

@Composable
fun HomeScreen(
    state: HomeUiState,
    actions: HomeActions = HomeActions(),
    modifier: Modifier = Modifier,
) {
    // 轮播 pager 提到外层：切页时列表与顶部栏共用同一个状态。
    val banners = (state as? HomeUiState.Content)?.banners.orEmpty()
    LaunchedEffect(Unit) { HomeTiming.mark("home-compose") }
    val bannerPager = rememberPagerState(pageCount = { banners.size.coerceAtLeast(1) })
    val listState = rememberLazyListState()
    // 模糊底与轮播卡同速上移：一个走一个钉着，抠开的位置就会错开。
    // 没有轮播图时这一层整个不参与（列表第 0 项不是轮播，不能按它算位移）。
    val hasBanner = banners.isNotEmpty()
    val bannerScrollPx = rememberBannerScrollPx(listState, hasBanner)
    // 顶栏压在轮播图上（白字）到落在页面底色上（深字）的过渡进度，跟着滚动走；
    // 没有轮播图就恒为落地态——否则一滑就变一次色，像坏了。
    val topBarCover = rememberTopBarCoverProgress(bannerScrollPx, hasBanner)
    // 状态栏图标与顶栏同进同退：压在剧照上是浅色，落到页面底色上换深色。
    // 开屏还盖着的时候不插嘴——那一屏的底色归开屏，图标由它自己设。
    if (!LocalSplashCovering.current) SyncStatusBarIcons(topBarCover)
    // 首屏可见后放行全局弹窗（条件与顺序见 HomeFirstScreenGate）
    HomeFirstScreenGate(contentReady = state is HomeUiState.Content)
    Box(
        modifier = modifier
            .fillMaxSize()
            .background(MaterialTheme.colorScheme.background),
    ) {
        HomeBannerBackdrop(
            banners = banners,
            pager = bannerPager,
            scrollOffsetPx = bannerScrollPx,
        )
        // 状态栏那一条由顶栏自己往上多画一截（见 HomeTopBar.topBarBackdrop）：
        // 只有一处画，才不会出现"上黑下白"的两截。
        CompositionLocalProvider(LocalHomeBannerPager provides bannerPager) {
            Box(modifier = Modifier.fillMaxSize().statusBarsPadding()) {
                when (state) {
                    is HomeUiState.Loading -> StarveilLoadingScreen()

                    is HomeUiState.Error -> Centered {
                        Column(horizontalAlignment = Alignment.CenterHorizontally) {
                            Text(text = state.message, color = starveilExtraColors.textMuted)
                            Button(
                                onClick = actions.onRetry,
                                modifier = Modifier.height(Spacing.xxl),
                            ) {
                                Text("重试")
                            }
                        }
                    }

                    is HomeUiState.Empty -> EmptyFeed(state = state, actions = actions)

                    is HomeUiState.Content -> HomeFeed(
                        state = state,
                        actions = actions,
                        listState = listState,
                        coverProgress = topBarCover,
                    )
                }
            }
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun HomeFeed(
    state: HomeUiState.Content,
    actions: HomeActions,
    listState: LazyListState,
    coverProgress: Float,
) {
    val categorySwitch = rememberCategorySwitch(state.selectedTypeId, actions.onSelectType)
    // 顶栏与横滑手势都走这个带淡入淡出的动作，两条路径的过渡才一致
    val feedActions = actions.copy(onSelectType = categorySwitch.select)
    Column(modifier = Modifier.fillMaxSize()) {
        HomeTopBar(
            hotWord = state.searchHot.firstOrNull().orEmpty(),
            actions = feedActions,
            types = state.types,
            selectedTypeId = state.selectedTypeId,
            coverProgress = coverProgress,
        )
        PullToRefreshBox(
            isRefreshing = state.isRefreshing,
            onRefresh = actions.onRefresh,
            modifier = Modifier.weight(1f),
        ) {
            Box(modifier = Modifier.fillMaxSize().then(categorySwitch.contentModifier())) {
                HomeFeedList(
                    state = state,
                    actions = feedActions,
                    listState = listState,
                    coverProgress = coverProgress,
                )
            }
        }
    }
}

/**
 * 首页正文：按 `home_modules` 决定哪些区块出现。
 *
 * 运营位为空（或模块开关关掉）时回退到内置区块，保证老后台配置下页面不空。
 */
@Composable
private fun HomeFeedList(
    state: HomeUiState.Content,
    actions: HomeActions,
    listState: LazyListState,
    coverProgress: Float,
) {
    val banner = LocalAdPlacements.current.banner
    val categoryIds = remember(state.types) { listOf(0) + state.types.map { it.id } }
    LaunchedEffect(state.selectedTypeId) { listState.scrollToItem(0) }
    if (state.isSwitching) {
        // 目标分类还在路上：上骨架，别把上一个分类的列表留在屏幕上骗人
        HomeFeedSkeleton()
    } else {
        LazyColumn(
            state = listState,
            modifier = Modifier
                .fillMaxSize()
                .categorySwipe(categoryIds, state.selectedTypeId, actions.onSelectType),
            // dock 铺在列表之上：底部留住它的高度，最后一条才滚得出来。
            contentPadding = PaddingValues(bottom = LocalDockInset.current),
        ) {
            homeSections(state, actions, banner, coverProgress)
        }
    }
}

/** 切分类时的骨架：轮播 + 两组「标题 + 三张竖卡」，形状与真实首页对齐。 */
@Composable
private fun HomeFeedSkeleton() {
    Column(
        modifier = Modifier
            .fillMaxSize()
            .padding(horizontal = Spacing.lg),
    ) {
        Spacer(Modifier.height(Spacing.md))
        SkeletonBlock(
            modifier = Modifier
                .fillMaxWidth()
                .aspectRatio(BANNER_RATIO),
            shape = AppShape.large,
        )
        repeat(SKELETON_ROWS) {
            Spacer(Modifier.height(Spacing.xl))
            SkeletonBlock(
                modifier = Modifier
                    .fillMaxWidth(SKELETON_TITLE_WIDTH)
                    .height(Spacing.lg),
            )
            Spacer(Modifier.height(Spacing.sm))
            Row(horizontalArrangement = Arrangement.spacedBy(Spacing.sm)) {
                repeat(SKELETON_COLUMNS) {
                    SkeletonBlock(
                        modifier = Modifier
                            .weight(1f)
                            .aspectRatio(POSTER_RATIO),
                    )
                }
            }
        }
    }
}

/** 骨架里标题条占的宽度比例：与「热度榜」那种两三个字的标题差不多长。 */
private const val SKELETON_TITLE_WIDTH = 0.32f

/** 骨架摆几组「标题 + 海报行」：两行刚好铺满一屏可见区域。 */
private const val SKELETON_ROWS = 2

/** 每行几张竖卡：与真实网格同列数。 */
private const val SKELETON_COLUMNS = 3
/**
 * 正文按后台 `home_modules` 的**顺序**铺：写了什么就按什么顺序出，没写的模块不出现。
 *
 * 编辑精选也是模块之一（`featured`），后台没开就不出这一块。
 */
private fun androidx.compose.foundation.lazy.LazyListScope.homeSections(
    state: HomeUiState.Content,
    actions: HomeActions,
    banner: AdPlacement,
    coverProgress: Float,
) {
    state.modules.forEach { module -> homeModuleSection(module, state, actions, coverProgress) }
    item { Spacer(Modifier.height(Spacing.xl)) }
    if (banner.drawable) {
        item { HomeBannerAd(creative = banner) }
    }
}

/** 一个模块一段；顺序由调用方按 `home_modules` 决定，这里只管怎么画。 */
private fun androidx.compose.foundation.lazy.LazyListScope.homeModuleSection(
    module: HomeModule,
    state: HomeUiState.Content,
    actions: HomeActions,
    coverProgress: Float,
) {
    when (module) {
        HomeModule.BANNER -> if (state.banners.isNotEmpty()) {
            item { BannerHero(state.banners, actions.onBannerClick, coverProgress) }
            item { Spacer(Modifier.height(Spacing.xs)) }
        }

        HomeModule.FEATURED -> if (state.featured.items.isNotEmpty()) {
            item {
                SectionTitle(
                    title = state.featured.title.ifBlank { "编辑精选" },
                    action = "更多",
                    onAction = { actions.onShortcut(HomeShortcut.ALL) },
                )
            }
            item { EditorialRow(items = state.featured.items, onVodClick = actions.onVodClick) }
        }

        HomeModule.LINKS -> if (state.links.isNotEmpty()) {
            item { Spacer(Modifier.height(Spacing.md)) }
            item { HomeLinksRow(links = state.links, onClick = actions.onLinkClick) }
        }

        HomeModule.CONTINUE -> if (state.continueWatching.isNotEmpty()) {
            item { ContinueWatchingSection(state.continueWatching, actions.onVodClick) }
        }

        HomeModule.BLOCKS -> items(state.blocks, key = { it.id }) { block ->
            HomeBlockSection(block = block, onVodClick = actions.onVodClick)
        }

        HomeModule.TOPIC -> if (state.topics.isNotEmpty()) {
            item { SectionTitle(title = "专题") }
            item { TopicRow(items = state.topics, onClick = actions.onTopicClick) }
        }

        HomeModule.LIVE -> if (state.lives.isNotEmpty()) {
            item { SectionTitle(title = "直播") }
            item { LiveRow(items = state.lives, onClick = actions.onLiveClick) }
        }

        HomeModule.HOT -> hotSection(state, actions)

        HomeModule.GUESS -> guessSection(state, actions)
    }
}

/** 热度榜：优先用后台配置；为空（老后端）时沿用「列表从第四条起」的切片。 */
private fun androidx.compose.foundation.lazy.LazyListScope.hotSection(
    state: HomeUiState.Content,
    actions: HomeActions,
) {
    val hotItems = state.hot.items.ifEmpty { state.items.drop(3) }
    item { SectionTitle(title = state.hot.title.ifBlank { "热度榜" }) }
    if (hotItems.isEmpty()) {
        item { RankRowPlaceholder() }
    } else {
        item { RankRow(items = hotItems, onVodClick = actions.onVodClick) }
    }
}

/** 猜你喜欢：同上，回退切片从第七条起。 */
private fun androidx.compose.foundation.lazy.LazyListScope.guessSection(
    state: HomeUiState.Content,
    actions: HomeActions,
) {
    // 末行不留空位：回退切片是"主列表去掉前 6 部"，三列时除不尽要补齐。
    val fallback = state.items.drop(GUESS_SKIP).ifEmpty { state.items }
    val guessItems = gridFilled(state.guess.items.ifEmpty { fallback }, state.columns)
    item { SectionTitle(title = state.guess.title.ifBlank { "猜你喜欢" }) }
    if (guessItems.isEmpty()) {
        item { PosterRowsPlaceholder(columns = state.columns) }
    } else {
        item {
            PosterRows(
                items = guessItems,
                columns = state.columns,
                onVodClick = actions.onVodClick,
            )
        }
    }
}

@Composable
private fun EmptyFeed(state: HomeUiState.Empty, actions: HomeActions) {
    Column(modifier = Modifier.fillMaxSize()) {
        HomeTopBar(
            hotWord = state.searchHot.firstOrNull().orEmpty(),
            actions = actions,
            types = state.types,
            selectedTypeId = state.selectedTypeId,
            // 空分类没有轮播图，顶栏底下就是页面底色：直接按"落地"态配色
            coverProgress = 1f,
        )
        // 空分类也不整页黑：先轮播占位，最后一句提示。
        Spacer(Modifier.height(Spacing.md))
        BannerPlaceholder()
        Spacer(Modifier.height(Spacing.xl))
        Text(
            text = state.message,
            style = MaterialTheme.typography.bodySmall,
            color = starveilExtraColors.textMuted,
            textAlign = TextAlign.Center,
            modifier = Modifier.fillMaxWidth(),
        )
        Spacer(Modifier.height(Spacing.xl))
    }
}

@Composable
private fun Centered(content: @Composable () -> Unit) {
    Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) { content() }
}

/**
 * 底部横幅广告：素材与落地页都由启动配置提供，feature 侧不拼 Intent、不弹 Toast。
 *
 * 点击交给 [LocalAdClick]（`:app` 注入）；落地页为空时不发跳转，免得打开一张空白页。
 * 调用方已按 [AdPlacement.drawable] 过滤，这里不画空态。
 */
@Composable
private fun HomeBannerAd(creative: AdPlacement) {
    val openLanding = LocalAdClick.current
    Column(modifier = Modifier.fillMaxWidth()) {
        Spacer(Modifier.height(Spacing.lg))
        AdCreativeCard(
            creative = creative,
            onClick = { if (creative.clickUrl.isNotBlank()) openLanding(creative.clickUrl) },
            modifier = Modifier.padding(horizontal = Spacing.pageHorizontal),
            aspectRatio = AD_WIDE_RATIO,
        )
        Spacer(Modifier.height(Spacing.xl))
    }
}

/** 猜你喜欢回退切片从第几条起：前 6 部通常已经出现在轮播或推荐条里。 */
private const val GUESS_SKIP = 6

/**
 * 截到整行：末行不足一整行时丢掉尾部，网格最后一行才不会空出格子。
 *
 * 不足一整行时原样返回——这时候"少两个"比"什么都不显示"更糟。
 */
private fun gridFilled(items: List<Vod>, columns: Int): List<Vod> {
    val cols = columns.coerceAtLeast(1)
    if (items.size < cols) return items
    return items.take(items.size - items.size % cols)
}

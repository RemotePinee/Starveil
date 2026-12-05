package com.starveil.feature.shortplay

import androidx.activity.compose.BackHandler
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.ime
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.union
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.starveil.core.designsystem.LocalDockInset
import com.starveil.core.designsystem.component.StarveilLoading
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.Motion
import com.starveil.core.designsystem.token.Spacing
import com.starveil.core.model.ShortPlay
import com.starveil.core.model.ShortPlayType

/** 播放器由 app 注入，播放与进入全集的操作由播放器负责。 */
@Composable
fun ShortPlayRoute(
    viewModel: ShortPlayViewModel,
    modifier: Modifier = Modifier,
    /** 一屏的播放器内容：(短剧, 本屏可播, 本屏画视频)；第三位只对画面归属的那页为真。 */
    playerContent: @Composable (ShortPlay, Boolean, Boolean, Boolean) -> Unit = { _, _, _, _ -> },
    navigation: ShortPlayNavigation = ShortPlayNavigation(),
    presentation: ShortPlayPresentation = ShortPlayPresentation(),
    /** 当前落页被整屏广告盖住：外层据此还掉解码器（不释放播放器）。 */
    onCoveredChange: (Boolean) -> Unit = {},
) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    val suggestions by viewModel.suggestions.collectAsStateWithLifecycle()
    ShortPlayScreen(
        state = state,
        suggestions = suggestions,
        // 顶部横滑条的分类：后台单独配的一小组，与分类页的全量分类不是同一组。
        tabs = viewModel.tabs,
        actions = ShortPlayActions(
            onTypeSelect = viewModel::selectType,
            onRetry = viewModel::retry,
            onRefresh = viewModel::refresh,
            onLoadMore = viewModel::loadMore,
            onPageSettled = viewModel::onPageSettled,
            onSearch = viewModel::suggest,
            onSearchClear = viewModel::clearSearch,
            onPickResult = viewModel::playFromSearch,
        ),
        modifier = modifier,
        onCoveredChange = onCoveredChange,
        playerContent = playerContent,
        navigation = navigation,
        presentation = presentation,
    )
}

data class ShortPlayActions(
    val onTypeSelect: (Int) -> Unit,
    val onRetry: () -> Unit,
    val onRefresh: () -> Unit,
    val onLoadMore: () -> Unit,
    val onPageSettled: (Int) -> Unit,
    val onSearch: (String) -> Unit,
    val onSearchClear: () -> Unit,
    val onPickResult: (ShortPlay) -> Unit,
)

@Composable
fun ShortPlayScreen(
    state: ShortPlayUiState,
    actions: ShortPlayActions,
    modifier: Modifier = Modifier,
    suggestions: List<ShortPlay> = emptyList(),
    /** 顶部横滑条的分类（后台单独配的一小组）；空则由顶部退回 [state] 的全量分类。 */
    tabs: List<ShortPlayType> = emptyList(),
    /** 一屏的播放器内容：(短剧, 本屏可播, 本屏画视频)；第三位只对画面归属的那页为真。 */
    playerContent: @Composable (ShortPlay, Boolean, Boolean, Boolean) -> Unit = { _, _, _, _ -> },
    navigation: ShortPlayNavigation = ShortPlayNavigation(),
    presentation: ShortPlayPresentation = ShortPlayPresentation(),
    /** 当前落页被整屏广告盖住：外层据此还掉解码器（不释放播放器）。 */
    onCoveredChange: (Boolean) -> Unit = {},
) {
    var adVisible by remember { mutableStateOf(false) }
    var searchExpanded by rememberSaveable { mutableStateOf(false) }
    var searchQuery by rememberSaveable { mutableStateOf("") }
    // 全集面板展开 / 开合动画期间：菜单与分类条不可点，避免叠出第二套导航。
    val menuLocked = presentation.seriesExpanded || presentation.interactionLocked
    val closeSearch = {
        searchQuery = ""
        actions.onSearchClear()
        searchExpanded = false
    }
    val searchState = rememberShortPlaySearchState(
        input = SearchSessionInput(
            expanded = searchExpanded,
            query = searchQuery,
            unavailable = adVisible || menuLocked,
        ),
        onExpandedChange = { open ->
            if (open) searchExpanded = true else closeSearch()
        },
        onQueryChange = { next ->
            searchQuery = next
            actions.onSearch(next)
        },
    )
    // 顶部横条与左右翻页共用同一份分类列表：页数 = 分类数，点第几个 chip 就滚到第几页。
    // tabs 来自启动配置，每次重组都会重新读一次 cached()。为 null 的那一刻列表会退回
    // state.types（另一组分类），项数与文案都变了——看起来就是「一级分类消失又出现」。
    // 留一份最近的非空值，避免中间这几帧换数据源。
    val categories = rememberStableCategories(tabs, state.types)
    // 挂 feed 的那一页：滑动全程锁在旧页，松手落页才换——滑过半就换会让左右两页的角色瞬间对调。
    // 顶部分类条的页数与左右翻页共用同一份列表：点第几个 chip 就滚到第几页
    val pager = rememberPagerState(pageCount = { categories.size.coerceAtLeast(1) })
    val ownerPage = rememberCategoryOwnerPage(pager)
    // 分类请求随落页发出（ownerPage 只在滚动结束后变），新分类的 feed 在落页之后组合。
    // 落页到数据回来这一段由占位层兜着：新分类的快照不再先铺成 Content——过期的列表会让
    // 已经空掉的分类先闪一整套浮层，这段时间的画面只有分类名——占位层只画它。
    // 快速连滑不会打乱：VM 里每次 selectType 都 ++generation 并取消上一发，迟到的结果被
    // isCurrentRequest 丢掉，只有最后落点那一类的数据会写进 state。点 chip 也会先调一次，
    // 这里同 id 的调用在 VM 里是空操作。
    LaunchedEffect(ownerPage) {
        // 先复位广告态：上一页的 feed 可能停在"被广告整屏盖住"，别把横滑永久锁死。
        adVisible = false
        categories.getOrNull(ownerPage)?.let { actions.onTypeSelect(it.id) }
    }
    val selectType = rememberTypeSelect(pager, categories, actions.onTypeSelect)
    val pageUi = ShortPlayPageUi(
        state = state,
        actions = actions,
        playerContent = playerContent,
        presentation = presentation.copy(interactionLocked = presentation.interactionLocked || searchExpanded),
        onAdVisible = { adVisible = it },
        onCoveredChange = onCoveredChange,
    )
    val pagerBlocked = adVisible || searchExpanded
    Box(modifier.fillMaxSize().background(starveilExtraColors.scrimStrong)) {
        ShortPlayCategoryPager(
            pager = pager,
            ownerPage = ownerPage,
            // 里层是竖屏 feed：横滑只在没有手势锁、非广告整屏且未展开搜索时开放。
            enabled = !presentation.interactionLocked && !pagerBlocked,
            pages = buildPagerPages(pageUi, categories),
        )
        SearchDismissScrim(visible = searchExpanded, onDismiss = closeSearch)
        ShortPlayTopChrome(
            visible = !adVisible,
            headerUi = ShortPlayHeaderUi(
                // 顶部只用后台单独配的那一小组成；没配才退回全量分类。
                categories = categories,
                // 选中态由 pager 位置派生：正在滑到的那一页就是高亮项。
                selectedTypeId = categories.getOrNull(pager.currentPage)?.id ?: state.selectedTypeId,
                // 下划线跟手指：连续页位置（当前页 + 页间偏移），不是松手才跳。
                progress = { pager.currentPage + pager.currentPageOffsetFraction },
                // 菜单不再是"打开抽屉"，而是进入独立的短剧分类页。
                onMenu = navigation.onCategories,
                onTypeSelect = selectType,
                locked = menuLocked,
                expansion = presentation.expansion,
                // 搜索由顶部图标原地形变为药丸，不再另起独立窗口覆盖。
                search = searchState,
            ),
            suggestions = suggestions,
            onPick = { play ->
                actions.onPickResult(play)
                searchQuery = ""
                searchExpanded = false
            },
            modifier = Modifier.align(Alignment.TopCenter),
        )
    }
}

/** 搜索展开时的柔和暗幕透明度：把底下的视频与右侧白心退后压暗，聚焦前景玻璃搜索区。 */
private const val SEARCH_SCRIM_ALPHA = 0.56f

/** 搜索状态组装输入：打包状态位避免 helper 函数触发 detekt 参数上限。 */
private data class SearchSessionInput(
    val expanded: Boolean,
    val query: String,
    val unavailable: Boolean,
)

/** 收敛顶部搜索的返回键、不可用态自动收起与状态组装，避免主屏函数分支过深。 */
@Composable
private fun rememberShortPlaySearchState(
    input: SearchSessionInput,
    onExpandedChange: (Boolean) -> Unit,
    onQueryChange: (String) -> Unit,
): ShortPlaySearchState {
    BackHandler(enabled = input.expanded) { onExpandedChange(false) }
    LaunchedEffect(input.unavailable) {
        if (input.unavailable && input.expanded) onExpandedChange(false)
    }
    return ShortPlaySearchState(
        expanded = input.expanded,
        query = input.query,
        enabled = !input.unavailable,
        onExpandedChange = onExpandedChange,
        onQueryChange = onQueryChange,
        onDismiss = { onExpandedChange(false) },
    )
}

@Composable
private fun rememberStableCategories(
    tabs: List<ShortPlayType>,
    fallback: List<ShortPlayType>,
): List<ShortPlayType> {
    val remembered = remember { mutableStateOf(emptyList<ShortPlayType>()) }
    if (tabs.isNotEmpty()) remembered.value = tabs
    return tabs.ifEmpty { remembered.value.ifEmpty { fallback } }
}

/** 搜索展开时的柔和压暗遮罩：阻隔误触视频并压低背景亮度，点空白处平滑收起搜索。 */
@Composable
private fun SearchDismissScrim(visible: Boolean, onDismiss: () -> Unit) {
    val scrimColor = starveilExtraColors.scrimStrong.copy(alpha = SEARCH_SCRIM_ALPHA)
    AnimatedVisibility(
        visible = visible,
        enter = fadeIn(tween(Motion.MediumMs)),
        exit = fadeOut(tween(Motion.ShortMs)),
    ) {
        Box(
            modifier = Modifier
                .fillMaxSize()
                .background(scrimColor)
                .clickable(
                    interactionSource = remember { MutableInteractionSource() },
                    indication = null,
                    onClick = onDismiss,
                ),
        )
    }
}

/** 广告屏是全屏素材：顶部整块（顶栏 + 搜索候选）随广告显隐收放，并避让软键盘与底部 dock。 */
@Composable
private fun ShortPlayTopChrome(
    visible: Boolean,
    headerUi: ShortPlayHeaderUi,
    suggestions: List<ShortPlay>,
    onPick: (ShortPlay) -> Unit,
    modifier: Modifier = Modifier,
) {
    // 键盘抬起时避让键盘，键盘落下时仍保留底部 dock 高度，避免玻璃卡向下溢进底栏里。
    val bottomInset = WindowInsets.ime.union(WindowInsets(bottom = LocalDockInset.current))
    AnimatedVisibility(visible = visible, modifier = modifier) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .windowInsetsPadding(bottomInset),
        ) {
            ShortPlayHeader(ui = headerUi)
            ShortPlaySearchCandidates(
                visible = headerUi.search.expanded,
                query = headerUi.search.query,
                candidates = suggestions,
                onPick = onPick,
                modifier = Modifier.padding(
                    start = Spacing.sm,
                    end = Spacing.sm,
                    top = Spacing.xs,
                    bottom = Spacing.md,
                ),
            )
        }
    }
}

/** 一页内容（竖屏 feed 或四种整屏态）的全部输入；打包传入是为了压住参数个数。 */
internal data class ShortPlayPageUi(
    val state: ShortPlayUiState,
    val actions: ShortPlayActions,
    val playerContent: @Composable (ShortPlay, Boolean, Boolean, Boolean) -> Unit,
    val presentation: ShortPlayPresentation,
    val onAdVisible: (Boolean) -> Unit,
    val onCoveredChange: (Boolean) -> Unit,
)

/** 落在当前页上的内容：竖屏 feed 原样交给它，Loading / 空 / 失败仍是整屏一页。 */
@Composable
internal fun ShortPlayPageContent(ui: ShortPlayPageUi) {
    when (val state = ui.state) {
        is ShortPlayUiState.Content -> ShortPlayFeed(
            state, ui.actions, ui.playerContent, ui.presentation,
            // 广告屏是全屏素材，顶部菜单/分类/搜索要收掉。
            onAdVisible = ui.onAdVisible,
            onCoveredChange = ui.onCoveredChange,
        )
        is ShortPlayUiState.Loading -> Box(Modifier.fillMaxSize(), Alignment.Center) {
            StarveilLoading()
        }
        is ShortPlayUiState.Empty -> ShortPlayEmptyNotice(state)
        is ShortPlayUiState.Error -> ShortPlayErrorNotice(state.message, ui.actions.onRetry)
    }
}

/**
 * 横滑 pager 里的两种页：owner 页给 [page]（feed 的全部输入），其余页交给 [placeholder]。
 *
 * 打包传入是为了压住参数个数；placeholder 只画占位，不建第二份列表。
 */
internal data class ShortPlayPagerPages(
    val page: ShortPlayPageUi,
    /** 非 owner 页画什么：该分类的占位（只有分类名与一条细线）。 */
    val placeholder: @Composable (Int) -> Unit,
    /**
     * 这一页该不该把 [page] 的 state 画上屏：state 必须属于本页分类。
     *
     * 切分类落页那一拍 state 还挂在上一类（`isRefreshing` 只打标记、不改分类），这一拍
     * 整页只剩占位层——否则上一类的 feed 连同右栏、入口条会先压在新分类上闪一下。
     */
    val onScreen: (Int) -> Boolean,
)

/**
 * 整屏文案态的公共排版：一列居中，标题与补充之间留一档行距。
 *
 * 空态与失败态共用这一层，两种文案才会落在屏幕上同一个位置——切分类时先空后失败（或反过来）
 * 不会看到文案上下跳。
 */
@Composable
private fun NoticeFrame(content: @Composable ColumnScope.() -> Unit) {
    Box(Modifier.fillMaxSize().padding(Spacing.pageHorizontal), Alignment.Center) {
        Column(
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.spacedBy(Spacing.sm),
            content = content,
        )
    }
}

/**
 * 空态：只有文案，没有按钮。
 *
 * 这里原来挂着一个「换一批」——分类里本来就一条内容都没有时，再点一次只是把同一张空页
 * 再拉一遍，屏幕上什么都不会变。要换内容得换分类（入口在顶部横滑条）或换关键词，
 * 所以第二行给的是"下一步能做什么"，而不是一个点了没反应的按钮。
 */
@Composable
private fun ShortPlayEmptyNotice(state: ShortPlayUiState.Empty) {
    NoticeFrame {
        Text(
            text = state.message,
            color = starveilExtraColors.onImage,
            style = MaterialTheme.typography.titleLarge,
        )
        if (state.hint.isNotEmpty()) {
            Text(
                text = state.hint,
                color = starveilExtraColors.textMuted,
                style = MaterialTheme.typography.bodyMedium,
            )
        }
    }
}

/** 失败态：重试是有效操作（同一个分类下一次请求真可能回来），按钮保留。 */
@Composable
private fun ShortPlayErrorNotice(message: String, onRetry: () -> Unit) {
    NoticeFrame {
        Text(
            text = message,
            color = starveilExtraColors.onImage,
            style = MaterialTheme.typography.titleLarge,
        )
        Button(onClick = onRetry) { Text(text = "重试") }
    }
}

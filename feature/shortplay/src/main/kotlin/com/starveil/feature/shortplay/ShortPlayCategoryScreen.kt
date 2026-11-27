package com.starveil.feature.shortplay

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontWeight
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.adamglin.PhosphorIcons
import com.adamglin.phosphoricons.Regular
import com.adamglin.phosphoricons.regular.ArrowLeft
import com.starveil.core.designsystem.LocalDockInset
import com.starveil.core.designsystem.interaction.hapticClick
import com.starveil.core.designsystem.component.StarveilLoadingScreen
import com.starveil.core.designsystem.mirrorIconInRtl
import com.starveil.core.designsystem.token.AppShape
import com.starveil.core.designsystem.token.IconSize
import com.starveil.core.designsystem.token.Spacing
import com.starveil.core.model.ShortPlay
import com.starveil.core.model.ShortPlayType

/**
 * 短剧分类页入口。
 *
 * 页面不持有 NavController，跳转全部走 [ShortPlayCategoryActions] 回调（AGENTS.md 第 8 节）。
 */
@Composable
fun ShortPlayCategoryRoute(
    viewModel: ShortPlayCategoryViewModel,
    onBack: () -> Unit,
    onPlay: (ShortPlay) -> Unit,
    modifier: Modifier = Modifier,
) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    ShortPlayCategoryScreen(
        state = state,
        actions = ShortPlayCategoryActions(
            onSelectParent = viewModel::selectParent,
            onSelectChild = viewModel::selectChild,
            onLoadMore = viewModel::loadMore,
            onRetry = viewModel::retry,
            onRefresh = viewModel::refresh,
            onPlay = onPlay,
            onBack = onBack,
        ),
        modifier = modifier,
    )
}

/**
 * 两级分类条固定在顶部，只有卡片网格滚动——用户点完一项要立刻看到自己在哪儿，
 * 让它滚走等于每次都得先滑回顶部。
 *
 * 底色与文字走 `colorScheme` 标准角色：这页不压画面，必须跟随浅色/深色主题。
 * 分类条用 [ShortPlayCategoryTone.OnSurface] 变体——剧场页那一条是固定白字（压封面），
 * 同一个组件两种底色，各取各的档位。
 */
@Composable
fun ShortPlayCategoryScreen(
    state: ShortPlayCategoryUiState,
    actions: ShortPlayCategoryActions,
    modifier: Modifier = Modifier,
) {
    Column(
        modifier = modifier
            .fillMaxSize()
            .background(MaterialTheme.colorScheme.background),
    ) {
        Column(modifier = Modifier.statusBarsPadding()) {
            ShortPlayCategoryTopBar(onBack = actions.onBack)
            ShortPlayCategoryTree(
                state = state,
                onSelectParent = actions.onSelectParent,
                onSelectChild = actions.onSelectChild,
            )
        }
        Box(modifier = Modifier.weight(1f)) {
            when {
                // 首帧改成骨架网格：整页只有一个居中转圈时，这一页滑进来在深色视频背景上
                // 几乎看不出位移（两边都是深色、内容为零）。成排的卡片形状能把"这一页正在推进来"
                // 表达出来，落页后真实卡片原位替换。
                state.isLoading && state.items.isEmpty() -> ShortPlayCategoryGridSkeleton()
                state.error != null && state.items.isEmpty() ->
                    ShortPlayCategoryNotice(message = state.error.orEmpty(), actionLabel = "重试") {
                        actions.onRetry()
                    }

                state.isEmpty -> ShortPlayCategoryNotice(message = EMPTY_TEXT, actionLabel = "刷新") {
                    actions.onRefresh()
                }

                else -> ShortPlayCategoryGrid(state = state, actions = actions)
            }
        }
    }
}

/** 首帧骨架：3 列 × 3 排卡片形状，与真实网格同一套栅格和间距。 */
@Composable
private fun ShortPlayCategoryGridSkeleton() {
    val block = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = SKELETON_ALPHA)
    Column(
        modifier = Modifier
            .fillMaxSize()
            .padding(top = Spacing.xs, start = Spacing.lg, end = Spacing.lg),
        verticalArrangement = Arrangement.spacedBy(Spacing.md),
    ) {
        repeat(SKELETON_ROWS) {
            Row(horizontalArrangement = Arrangement.spacedBy(Spacing.sm)) {
                repeat(COLUMNS) {
                    Column(modifier = Modifier.weight(1f)) {
                        Box(
                            modifier = Modifier
                                .fillMaxWidth()
                                .aspectRatio(SKELETON_POSTER_RATIO)
                                .clip(AppShape.medium)
                                .background(block),
                        )
                        Box(
                            modifier = Modifier
                                .padding(top = Spacing.xs)
                                .fillMaxWidth(SKELETON_TITLE_WIDTH)
                                .height(Spacing.xxs)
                                .clip(AppShape.small)
                                .background(block),
                        )
                    }
                }
            }
        }
    }
}

/** 骨架屏用到的三个常量：行数、海报比例、标题条宽度占比。 */
private const val SKELETON_ROWS = 3
private const val SKELETON_POSTER_RATIO = 2f / 3f
private const val SKELETON_TITLE_WIDTH = 0.72f
private const val SKELETON_ALPHA = 0.35f

/** 顶栏：返回 + 标题。分类页不挂搜索入口——导航全靠分类条本身。 */
@Composable
private fun ShortPlayCategoryTopBar(onBack: () -> Unit) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .height(Spacing.rowHeight)
            .padding(horizontal = Spacing.xs),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        IconButton(onClick = onBack) {
            Icon(
                imageVector = PhosphorIcons.Regular.ArrowLeft,
                contentDescription = "返回",
                tint = MaterialTheme.colorScheme.onBackground,
                modifier = Modifier.size(IconSize.md).mirrorIconInRtl(),
            )
        }
        Text(
            text = "短剧分类",
            style = MaterialTheme.typography.titleLarge,
            fontWeight = FontWeight.SemiBold,
            color = MaterialTheme.colorScheme.onBackground,
            modifier = Modifier.weight(1f),
        )
    }
}

/**
 * 两级分类条。
 *
 * - 一级只有 ≥2 个父分类时才出现：只有一个时直接展示它的二级，不留一条单选项 tab；
 * - 两行首项都是客户端虚拟的「全部」（id 0）：二级的「全部」按父分类查，一级的「全部」
 *   把每个父分类的 id 一起下发（`ShortPlayCategoryUiState.queryTypeIds` → 后端 `type_ids`
 *   取并集，每个父分类仍各带自己的子分类）；只有分类树为空时才落回仓库默认短剧分类；
 * - 一级选「全部」时二级行不收起：改为平铺所有父分类的子分类（见
 *   `ShortPlayCategoryUiState.visibleChildren`），用户仍能按子分类筛选；两个父分类下都挂了
 *   子分类时这一行会变得很长，它本来就是横滑的；
 * - 父分类都没有子分类时二级行整行不出现（老配置只填了叶子分类）；
 * - 两行都不画下划线（下划线只属于剧场页），层级靠字号差：一级 17sp、二级 15sp；
 *   行高同时各降一档，两行之间只留约 8dp，读作同一组的两层（见 [ShortPlayCategoryRowLayout]）。
 */
@Composable
private fun ShortPlayCategoryTree(
    state: ShortPlayCategoryUiState,
    onSelectParent: (Int) -> Unit,
    onSelectChild: (Int) -> Unit,
) {
    if (state.isEmptyTree) {
        Text(
            text = "后台暂无分类",
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.padding(horizontal = Spacing.lg, vertical = Spacing.sm),
        )
        return
    }
    if (state.showParents) {
        ShortPlayCategoryRow(
            categories = withAllOption(state.parents),
            selectedTypeId = state.selectedParentId,
            enabled = true,
            onSelect = onSelectParent,
            // 分类项自己带 Spacing.xs 内边距，行留白要减掉它：第一项的文字左缘才压在海报左边缘那条竖线上
            horizontalPadding = Spacing.lg - Spacing.xs,
            tone = ShortPlayCategoryTone.OnSurface,
            showIndicator = false,
            layout = ShortPlayCategoryRowLayout.Primary,
            // 左对齐：分类从左边读起，不居中；文字左缘与下面的海报网格落在同一条竖线上
            centered = false,
        )
    }
    if (state.showChildren) {
        ShortPlayCategoryRow(
            categories = withAllOption(state.visibleChildren),
            selectedTypeId = state.selectedChildId,
            enabled = true,
            onSelect = onSelectChild,
            // 同上：两行分类条的第一项文字都与海报网格左对齐
            horizontalPadding = Spacing.lg - Spacing.xs,
            tone = ShortPlayCategoryTone.OnSurface,
            showIndicator = false,
            layout = ShortPlayCategoryRowLayout.Secondary,
            centered = false,
        )
    }
}

/** 分类行 = 虚拟「全部」+ 本级分类；一级、二级共用。 */
private fun withAllOption(categories: List<ShortPlayType>): List<ShortPlayType> =
    listOf(ShortPlayType(id = ALL_CATEGORY_ID, name = ALL_CATEGORY_LABEL)) + categories

/** 三列卡片网格。按列数把列表切成行，避免在 LazyColumn 里嵌 LazyVerticalGrid。 */
@Composable
private fun ShortPlayCategoryGrid(state: ShortPlayCategoryUiState, actions: ShortPlayCategoryActions) {
    val listState = rememberLazyListState()
    // 换分类后回到顶部：结果集整批换了，停在原位会看到"剩下半屏都是空的"
    LaunchedEffect(state.selectedParentId, state.selectedChildId) { listState.scrollToItem(0) }
    LazyColumn(
        state = listState,
        modifier = Modifier.fillMaxSize(),
        // 二级行本身只余约 4dp 留白，这里再垫 4dp：分类条到首排海报落回 8dp 这一档
        // 底部多留一份 dock 占位：分类页这一族是"dock 常驻在上层"，不留就会被挡住最后一行
        contentPadding = PaddingValues(top = Spacing.xs, bottom = Spacing.lg + LocalDockInset.current),
        verticalArrangement = Arrangement.spacedBy(Spacing.md),
    ) {
        items(items = state.items.chunked(COLUMNS), key = { row -> row.first().id }) { row ->
            ShortPlayGridRow(row = row, onPlay = actions.onPlay)
        }
        item(key = FOOTER_KEY) {
            ShortPlayGridFooter(isLoadingMore = state.isLoadingMore, hasMore = state.hasMore)
        }
    }
    LoadMoreEffect(state = state, listState = listState, onLoadMore = actions.onLoadMore)
}

@Composable
private fun ShortPlayGridRow(row: List<ShortPlay>, onPlay: (ShortPlay) -> Unit) {
    Row(
        modifier = Modifier.padding(horizontal = Spacing.lg),
        horizontalArrangement = Arrangement.spacedBy(Spacing.sm),
    ) {
        row.forEach { play ->
            ShortPlayPosterCard(
                play = play,
                onClick = { onPlay(play) },
                modifier = Modifier.weight(1f),
            )
        }
        // 最后一行不足列数时补空位，保持卡片宽度一致
        repeat(COLUMNS - row.size) { Spacer(Modifier.weight(1f)) }
    }
}

/**
 * 触底加载。
 *
 * 键里带上 `items.size`：一页数据接上后如果仍在屏幕底部（比如平板一屏放得下），
 * 状态不变就不会重新触发，分页会卡住；数量一变就再判一次。
 */
@Composable
private fun LoadMoreEffect(
    state: ShortPlayCategoryUiState,
    listState: LazyListState,
    onLoadMore: () -> Unit,
) {
    val nearEnd by remember(listState) {
        derivedStateOf {
            val info = listState.layoutInfo
            val last = info.visibleItemsInfo.lastOrNull()?.index ?: -1
            last >= info.totalItemsCount - LOAD_MORE_THRESHOLD
        }
    }
    // 拆成两步判断：三个条件写一行会触发 detekt 的 ComplexCondition
    val shouldLoad = nearEnd && state.hasMore
    LaunchedEffect(shouldLoad, state.items.size) {
        if (shouldLoad && !state.isLoading) onLoadMore()
    }
}

@Composable
private fun ShortPlayGridFooter(isLoadingMore: Boolean, hasMore: Boolean) {
    Box(
        modifier = Modifier
            .fillMaxWidth()
            .padding(vertical = Spacing.lg),
        contentAlignment = Alignment.Center,
    ) {
        when {
            isLoadingMore -> CircularProgressIndicator(modifier = Modifier.size(IconSize.item))
            // 还有下一页但还没开始拉：底部不占文字，也不提前说"到底了"
            hasMore -> Unit
            else -> Text(
                text = END_TEXT,
                style = MaterialTheme.typography.labelSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}

/** 空结果 / 失败：一句提示 + 一个动作，不跳整页错误态。 */
@Composable
private fun ShortPlayCategoryNotice(message: String, actionLabel: String, onAction: () -> Unit) {
    Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
        Column(horizontalAlignment = Alignment.CenterHorizontally) {
            Text(text = message, color = MaterialTheme.colorScheme.onSurfaceVariant)
            Text(
                text = actionLabel,
                color = MaterialTheme.colorScheme.primary,
                modifier = Modifier
                    .padding(top = Spacing.sm)
                    .hapticClick(onClick = onAction),
            )
        }
    }
}

private const val COLUMNS = 3

/** 距底部还有几行时开始拉下一页：留出缓冲，滑到底时数据已经在了。 */
private const val LOAD_MORE_THRESHOLD = 3

private const val FOOTER_KEY = "shortplay-category-footer"

private const val EMPTY_TEXT = "这个分类还没有短剧"

private const val END_TEXT = "已经到底了"

package com.starveil.feature.rank

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.starveil.core.designsystem.component.StarveilLoadingScreen
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.Spacing

/**
 * 榜单页入口。
 *
 * 版式只有一套：标题 + 日/周/月分段 + 榜单列表。
 * 分类维度已移除——排行榜回答"这段时间全站在看什么"，
 * 分类浏览在首页与筛选页已经有了。
 */
@Composable
fun RankRoute(
    viewModel: RankViewModel,
    onVodClick: (Int) -> Unit,
    modifier: Modifier = Modifier,
) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    RankScreen(
        state = state,
        actions = RankActions(
            onOrderSelect = viewModel::selectOrder,
            onLoadMore = viewModel::loadMore,
            onRetry = viewModel::retry,
            onVodClick = onVodClick,
        ),
        modifier = modifier,
    )
}

/**
 * 固定顶栏（标题 + 维度说明 + 日/周/月分段）+ 可替换的内容区。
 *
 * 顶栏**不随加载状态变化**：Loading / Empty / Error 只替换内容区，
 * 用户永远能切维度，不会卡死在错误页上回不去。
 */
@Composable
fun RankScreen(
    state: RankUiState,
    actions: RankActions,
    modifier: Modifier = Modifier,
) {
    Column(
        modifier = modifier
            .fillMaxSize()
            .background(MaterialTheme.colorScheme.background)
            .statusBarsPadding(),
    ) {
        RankHeader(state = state, actions = actions)
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .weight(1f),
        ) {
            RankBody(state = state, actions = actions)
        }
    }
}

@Composable
private fun RankHeader(
    state: RankUiState,
    actions: RankActions,
) {
    Column(modifier = Modifier.fillMaxWidth().padding(top = Spacing.md)) {
        Text(
            text = RANK_TITLE,
            style = MaterialTheme.typography.displaySmall,
            fontWeight = FontWeight.Bold,
            color = MaterialTheme.colorScheme.onSurface,
            modifier = Modifier.padding(horizontal = Spacing.pageHorizontal),
        )
        Text(
            text = periodHint(state.order),
            style = MaterialTheme.typography.bodySmall,
            color = starveilExtraColors.textFaint,
            modifier = Modifier.padding(
                start = Spacing.pageHorizontal,
                end = Spacing.pageHorizontal,
                top = Spacing.xxs,
            ),
        )
        RankPeriodTabs(
            selected = state.order,
            onSelect = actions.onOrderSelect,
            modifier = Modifier.padding(
                start = Spacing.pageHorizontal,
                end = Spacing.pageHorizontal,
                top = Spacing.md,
            ),
        )
    }
}

/** 内容区只切分支，不改动顶栏。 */
@Composable
private fun RankBody(state: RankUiState, actions: RankActions) {
    when (val board = state.board) {
        RankBoardState.Idle, RankBoardState.Loading -> StarveilLoadingScreen()

        RankBoardState.Empty -> RankStateMessage(
            title = "暂无播放数据",
            message = "这段时间还没有人看过片，换个维度试试",
            actionLabel = "重试",
            onAction = actions.onRetry,
        )

        is RankBoardState.Error -> RankStateMessage(
            title = "榜单加载失败",
            message = board.message,
            actionLabel = "重试",
            onAction = actions.onRetry,
        )

        // 换维度直接替换列表，不叠进度条：那条细线闪得比内容还抢眼，
        // 而列表本来就不清空，用户点完看到的就是新数据
        is RankBoardState.Content -> RankBoardList(board = board, actions = actions)
    }
}

private const val RANK_TITLE = "排行榜"

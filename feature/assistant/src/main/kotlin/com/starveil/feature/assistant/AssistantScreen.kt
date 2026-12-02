package com.starveil.feature.assistant

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.adamglin.PhosphorIcons
import com.adamglin.phosphoricons.Regular
import com.adamglin.phosphoricons.regular.ArrowLeft
import com.adamglin.phosphoricons.regular.Plus
import com.starveil.core.designsystem.mirrorIconInRtl
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.AppShape
import com.starveil.core.designsystem.token.IconSize
import com.starveil.core.designsystem.token.Spacing
import com.starveil.core.model.AssistantCard

/**
 * AI 找片页（Android 端）。
 *
 * 顶栏纯文字品牌标题（无左上角图标）、实时 Agent 步骤提示、横向海报滑轨与未收录求片卡片。
 */
@Composable
fun AssistantRoute(
    viewModel: AssistantViewModel,
    onBack: () -> Unit,
    onCardClick: (AssistantCard, Int) -> Unit,
    modifier: Modifier = Modifier,
) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    AssistantScreen(
        state = state,
        actions = AssistantActions(
            onBack = onBack,
            onInputChange = viewModel::onInputChange,
            onSend = viewModel::send,
            onAsk = viewModel::ask,
            onRetry = viewModel::retry,
            onStop = viewModel::stop,
            onNewChat = viewModel::reset,
            onCardClick = onCardClick,
            onWishlistClick = viewModel::requestWishlist,
        ),
        modifier = modifier,
    )
}

/** 页面回调集合，避免 Composable 参数越堆越多。 */
data class AssistantActions(
    val onBack: () -> Unit,
    val onInputChange: (String) -> Unit,
    val onSend: () -> Unit,
    val onAsk: (String) -> Unit,
    val onRetry: () -> Unit,
    val onStop: () -> Unit,
    val onNewChat: () -> Unit,
    val onCardClick: (AssistantCard, Int) -> Unit,
    val onWishlistClick: (AssistantCard) -> Unit,
)

@Composable
private fun AssistantScreen(
    state: AssistantUiState,
    actions: AssistantActions,
    modifier: Modifier = Modifier,
) {
    Column(
        modifier = modifier
            .fillMaxSize()
            .background(MaterialTheme.colorScheme.background)
            .statusBarsPadding()
            .navigationBarsPadding()
            .imePadding(),
    ) {
        Header(state = state, onBack = actions.onBack, onNewChat = actions.onNewChat)
        Conversation(
            state = state,
            actions = actions,
            modifier = Modifier.weight(1f),
        )
        InputBar(state = state, actions = actions)
    }
}

@Composable
private fun Header(state: AssistantUiState, onBack: () -> Unit, onNewChat: () -> Unit) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = Spacing.pageHorizontal, vertical = Spacing.sm),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(Spacing.md),
    ) {
        Surface(
            onClick = onBack,
            shape = AppShape.full,
            color = starveilExtraColors.chipBackground,
            modifier = Modifier.size(Spacing.controlTight),
        ) {
            Box(contentAlignment = Alignment.Center) {
                Icon(
                    imageVector = PhosphorIcons.Regular.ArrowLeft,
                    contentDescription = "返回",
                    tint = MaterialTheme.colorScheme.onBackground,
                    modifier = Modifier.size(IconSize.item).mirrorIconInRtl(),
                )
            }
        }
        HeaderTitle(isLoading = state.isLoading, statusText = state.statusText)
        Spacer(Modifier.weight(1f))
        if (!isEmptyState(state)) {
            Surface(
                onClick = onNewChat,
                shape = AppShape.full,
                color = starveilExtraColors.chipBackground,
            ) {
                Row(
                    modifier = Modifier.padding(horizontal = Spacing.md, vertical = Spacing.sm),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(Spacing.xs),
                ) {
                    Icon(
                        imageVector = PhosphorIcons.Regular.Plus,
                        contentDescription = null,
                        tint = MaterialTheme.colorScheme.onSurface,
                        modifier = Modifier.size(IconSize.sm),
                    )
                    Text(
                        text = "新对话",
                        style = MaterialTheme.typography.labelMedium,
                        color = MaterialTheme.colorScheme.onSurface,
                    )
                }
            }
        }
    }
}

/** 顶栏纯文字标题（不放左上角图标）。 */
@Composable
private fun HeaderTitle(isLoading: Boolean, statusText: String?) {
    Column {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(Spacing.xs),
        ) {
            Text(
                text = "Starveil",
                style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.SemiBold),
                color = MaterialTheme.colorScheme.onBackground,
            )
            Surface(
                shape = AppShape.extraSmall,
                color = starveilExtraColors.chipBackground,
            ) {
                Text(
                    text = "AI",
                    style = MaterialTheme.typography.labelSmall.copy(fontWeight = FontWeight.SemiBold),
                    color = MaterialTheme.colorScheme.primary,
                    modifier = Modifier.padding(horizontal = Spacing.xs, vertical = Spacing.xxs),
                )
            }
        }
        Text(
            text = if (isLoading) (statusText ?: "正在检索片库…") else "片库智能选片",
            style = MaterialTheme.typography.labelSmall,
            color = if (isLoading) MaterialTheme.colorScheme.primary else starveilExtraColors.textFaint,
        )
    }
}

private fun isEmptyState(state: AssistantUiState): Boolean {
    val noCurrent = state.question.isBlank() && state.answer.isBlank() && state.cards.isEmpty()
    val noStatus = !state.isLoading && state.error == null && state.degradedReason == null
    return state.history.isEmpty() && noCurrent && noStatus
}

@Composable
private fun Conversation(
    state: AssistantUiState,
    actions: AssistantActions,
    modifier: Modifier = Modifier,
) {
    if (isEmptyState(state)) {
        Box(
            modifier = modifier.fillMaxWidth(),
            contentAlignment = Alignment.Center,
        ) {
            Hint(actions.onAsk)
        }
        return
    }
    val listState = rememberLazyListState()
    LaunchedEffect(
        state.history.size,
        state.question,
        state.answer.length,
        state.cards.size,
        state.isLoading,
    ) {
        val total = listState.layoutInfo.totalItemsCount
        if (total > 0) {
            listState.animateScrollToItem(total - 1)
        }
    }
    LazyColumn(
        state = listState,
        modifier = modifier.fillMaxWidth(),
        contentPadding = PaddingValues(
            start = Spacing.pageHorizontal,
            end = Spacing.pageHorizontal,
            top = Spacing.sm,
            bottom = Spacing.md,
        ),
        verticalArrangement = Arrangement.spacedBy(Spacing.md),
    ) {
        state.history.forEach { turn ->
            historyTurnItems(turn, state.wishlistHits, actions)
        }
        activeTurnItems(state, actions)
    }
}

private fun LazyListScope.historyTurnItems(
    turn: AssistantTurn,
    wishlistHits: Map<String, Int>,
    actions: AssistantActions,
) {
    item(key = "h-${turn.id}-q") { UserQuestion(turn.question) }
    if (turn.degradedReason != null) {
        item(key = "h-${turn.id}-deg") { DegradedHint(turn.degradedReason) }
    }
    if (turn.answer.isNotBlank()) {
        item(key = "h-${turn.id}-a") {
            AssistantAnswerCard(
                text = turn.answer,
                isStreaming = false,
                resultCount = turn.cards.size,
            )
        }
    }
    if (turn.cards.isNotEmpty()) {
        item(key = "h-${turn.id}-cards") {
            AssistantCardsRail(
                cards = turn.cards,
                wishlistHits = wishlistHits,
                onCardClick = actions.onCardClick,
                onWishlistClick = actions.onWishlistClick,
            )
        }
    }
    if (turn.error != null) {
        item(key = "h-${turn.id}-err") { ErrorRow(turn.error, actions.onRetry) }
    }
}

private fun LazyListScope.activeTurnItems(
    state: AssistantUiState,
    actions: AssistantActions,
) {
    if (state.question.isNotBlank()) {
        item(key = "question") { UserQuestion(state.question) }
    }
    if (state.degradedReason != null) {
        item(key = "degraded") { DegradedHint(state.degradedReason) }
    }
    if (state.isLoading && state.answer.isBlank()) {
        item(key = "thinking") { AssistantThinkingBlock(state.statusText) }
    }
    if (state.answer.isNotBlank()) {
        item(key = "answer") {
            AssistantAnswerCard(
                text = state.answer,
                isStreaming = state.isLoading,
                resultCount = state.cards.size,
            )
        }
    }
    if (state.cards.isNotEmpty()) {
        item(key = "active-cards") {
            AssistantCardsRail(
                cards = state.cards,
                wishlistHits = state.wishlistHits,
                onCardClick = actions.onCardClick,
                onWishlistClick = actions.onWishlistClick,
            )
        }
    }
    if (!state.isLoading && state.error != null) {
        item(key = "error") { ErrorRow(state.error, actions.onRetry) }
    }
}

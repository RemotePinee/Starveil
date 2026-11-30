package com.starveil.feature.assistant

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.adamglin.PhosphorIcons
import com.adamglin.phosphoricons.Regular
import com.adamglin.phosphoricons.regular.ArrowLeft
import com.adamglin.phosphoricons.regular.PaperPlaneTilt
import com.starveil.core.designsystem.mirrorIconInRtl
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.AppShape
import com.starveil.core.designsystem.token.IconSize
import com.starveil.core.designsystem.token.Spacing
import com.starveil.core.model.AssistantCard

/**
 * AI 找片页。
 *
 * 入口等 owner 的 Lottie 调 `HomeActions.onAssistant`；本轮页面已完成：
 * - 一句输入 → SSE 流式回答 + 结果卡；
 * - 降级（额度/Redis/模型不可用）只提示"关键词搜索"，不把页面变成错误页；
 * - 卡片整卡点击，跳转与埋点由 `:app` 负责，feature 不认识导航也不发埋点请求。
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
            onRetry = viewModel::retry,
            onCardClick = onCardClick,
        ),
        modifier = modifier,
    )
}

/** 页面回调集合，避免 Composable 参数越堆越多（detekt 上限 5 个）。 */
data class AssistantActions(
    val onBack: () -> Unit,
    val onInputChange: (String) -> Unit,
    val onSend: () -> Unit,
    val onRetry: () -> Unit,
    val onCardClick: (AssistantCard, Int) -> Unit,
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
            .imePadding(),
    ) {
        Header(onBack = actions.onBack)
        Conversation(
            state = state,
            actions = actions,
            modifier = Modifier.weight(1f),
        )
        InputBar(state = state, actions = actions)
    }
}

@Composable
private fun Header(onBack: () -> Unit) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = Spacing.lg, vertical = Spacing.sm),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(Spacing.md),
    ) {
        Surface(
            onClick = onBack,
            shape = AppShape.full,
            color = starveilExtraColors.chipBackground,
            modifier = Modifier.size(Spacing.xxl + Spacing.sm),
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
        Text(
            text = "AI 找片",
            style = MaterialTheme.typography.titleMedium,
            color = MaterialTheme.colorScheme.onBackground,
        )
    }
}

@Composable
private fun Conversation(
    state: AssistantUiState,
    actions: AssistantActions,
    modifier: Modifier = Modifier,
) {
    val listState = rememberLazyListState()
    val itemCount = (if (state.answer.isBlank()) 0 else 1) + state.cards.size
    LaunchedEffect(itemCount, state.isLoading) {
        if (itemCount > 0) listState.animateScrollToItem(itemCount - 1)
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
        if (state.degradedReason != null) {
            item(key = "degraded") { DegradedHint(state.degradedReason) }
        }
        if (state.answer.isNotBlank()) {
            item(key = "answer") {
                Text(
                    text = state.answer,
                    style = MaterialTheme.typography.bodyLarge,
                    color = MaterialTheme.colorScheme.onBackground,
                )
            }
        }
        itemsIndexed(state.cards, key = { _, card -> card.vodId }) { index, card ->
            AssistantVodCard(
                card = card,
                reason = card.reason,
                onClick = { actions.onCardClick(card, index + 1) },
            )
        }
        if (state.isLoading) {
            item(key = "loading") { LoadingRow() }
        } else if (state.error != null) {
            item(key = "error") { ErrorRow(state.error, actions.onRetry) }
        } else if (itemCount == 0 && state.answer.isBlank()) {
            item(key = "hint") { Hint() }
        }
    }
}

@Composable
private fun DegradedHint(reason: String?) {
    Text(
        text = degradedText(reason),
        style = MaterialTheme.typography.bodySmall,
        color = starveilExtraColors.textMuted,
    )
}

private fun degradedText(reason: String?): String = when (reason) {
    "quota_exceeded" -> "今日对话次数已用完，已改为关键词搜索"
    "redis_unavailable" -> "助手暂时降级为关键词搜索"
    "model_unavailable" -> "AI 暂时不可用，已改为关键词搜索"
    "guest_keyword" -> "登录后可以连续追问；当前用关键词搜索"
    "too_many_streams" -> "当前同时对话的人太多，请稍后再试"
    else -> "已改为关键词搜索"
}

@Composable
private fun LoadingRow() {
    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(Spacing.sm),
    ) {
        CircularProgressIndicator(modifier = Modifier.size(IconSize.sm))
        Text(
            text = "正在找片…",
            style = MaterialTheme.typography.bodySmall,
            color = starveilExtraColors.textMuted,
        )
    }
}

@Composable
private fun ErrorRow(message: String, onRetry: () -> Unit) {
    Column(verticalArrangement = Arrangement.spacedBy(Spacing.xs)) {
        Text(
            text = message,
            style = MaterialTheme.typography.bodyMedium,
            color = starveilExtraColors.textMuted,
        )
        Surface(onClick = onRetry, shape = AppShape.full, color = starveilExtraColors.chipBackground) {
            Text(
                text = "重试",
                style = MaterialTheme.typography.labelLarge,
                color = MaterialTheme.colorScheme.primary,
                modifier = Modifier.padding(horizontal = Spacing.lg, vertical = Spacing.sm),
            )
        }
    }
}

@Composable
private fun Hint() {
    Text(
        text = "告诉我你想看什么，比如「2024 年的悬疑剧」或「有粤语版的电影」",
        style = MaterialTheme.typography.bodyMedium,
        color = starveilExtraColors.textMuted,
    )
}

@Composable
private fun InputBar(state: AssistantUiState, actions: AssistantActions) {
    val canSend = state.input.isNotBlank() && !state.isLoading
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = Spacing.pageHorizontal, vertical = Spacing.sm),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(Spacing.sm),
    ) {
        Surface(
            modifier = Modifier.weight(1f),
            shape = AppShape.full,
            color = starveilExtraColors.chipBackground,
        ) {
            Box(modifier = Modifier.padding(horizontal = Spacing.lg, vertical = Spacing.md)) {
                if (state.input.isEmpty()) {
                    Text(
                        text = "想看什么？",
                        style = MaterialTheme.typography.bodyMedium,
                        color = starveilExtraColors.textFaint,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
                BasicTextField(
                    value = state.input,
                    onValueChange = actions.onInputChange,
                    textStyle = MaterialTheme.typography.bodyMedium.copy(
                        color = MaterialTheme.colorScheme.onSurface,
                    ),
                    cursorBrush = SolidColor(MaterialTheme.colorScheme.primary),
                    maxLines = 4,
                    keyboardOptions = KeyboardOptions(imeAction = ImeAction.Send),
                    keyboardActions = KeyboardActions(onSend = { actions.onSend() }),
                    modifier = Modifier.fillMaxWidth(),
                )
            }
        }
        Surface(
            onClick = { if (canSend) actions.onSend() },
            enabled = canSend,
            shape = AppShape.full,
            color = if (canSend) {
                MaterialTheme.colorScheme.primary
            } else {
                starveilExtraColors.chipBackground
            },
            modifier = Modifier.size(Spacing.controlTight),
        ) {
            Box(contentAlignment = Alignment.Center) {
                Icon(
                    imageVector = PhosphorIcons.Regular.PaperPlaneTilt,
                    contentDescription = "发送",
                    tint = if (canSend) {
                        MaterialTheme.colorScheme.onPrimary
                    } else {
                        starveilExtraColors.textFaint
                    },
                    modifier = Modifier.size(IconSize.item).mirrorIconInRtl(),
                )
            }
        }
    }
}

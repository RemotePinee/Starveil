package com.starveil.feature.assistant

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import com.adamglin.PhosphorIcons
import com.adamglin.phosphoricons.Fill
import com.adamglin.phosphoricons.Regular
import com.adamglin.phosphoricons.fill.PaperPlaneTilt
import com.adamglin.phosphoricons.fill.Stop
import com.adamglin.phosphoricons.regular.ArrowClockwise
import com.adamglin.phosphoricons.regular.MagnifyingGlass
import com.adamglin.phosphoricons.regular.WarningCircle
import com.starveil.core.designsystem.mirrorIconInRtl
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.AppShape
import com.starveil.core.designsystem.token.IconSize
import com.starveil.core.designsystem.token.Spacing

@Composable
internal fun DegradedHint(reason: String?) {
    Surface(
        shape = AppShape.medium,
        color = starveilExtraColors.surfaceCard,
        modifier = Modifier.fillMaxWidth(),
    ) {
        Row(
            modifier = Modifier.padding(horizontal = Spacing.md, vertical = Spacing.sm),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(Spacing.sm),
        ) {
            Icon(
                imageVector = PhosphorIcons.Regular.MagnifyingGlass,
                contentDescription = null,
                tint = MaterialTheme.colorScheme.primary,
                modifier = Modifier.size(IconSize.sm),
            )
            Text(
                text = degradedText(reason),
                style = MaterialTheme.typography.bodySmall,
                color = starveilExtraColors.textMuted,
            )
        }
    }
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
internal fun ErrorRow(message: String, onRetry: () -> Unit) {
    Surface(
        shape = AppShape.medium,
        color = MaterialTheme.colorScheme.errorContainer,
        modifier = Modifier.fillMaxWidth(),
    ) {
        Column(
            modifier = Modifier.padding(Spacing.md),
            verticalArrangement = Arrangement.spacedBy(Spacing.sm),
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(Spacing.sm),
            ) {
                Icon(
                    imageVector = PhosphorIcons.Regular.WarningCircle,
                    contentDescription = null,
                    tint = MaterialTheme.colorScheme.onErrorContainer,
                    modifier = Modifier.size(IconSize.sm),
                )
                Text(
                    text = message,
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onErrorContainer,
                )
            }
            Surface(
                onClick = onRetry,
                shape = AppShape.full,
                color = starveilExtraColors.surfaceCard,
            ) {
                Row(
                    modifier = Modifier.padding(horizontal = Spacing.md, vertical = Spacing.sm),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(Spacing.xs),
                ) {
                    Icon(
                        imageVector = PhosphorIcons.Regular.ArrowClockwise,
                        contentDescription = null,
                        tint = MaterialTheme.colorScheme.primary,
                        modifier = Modifier.size(IconSize.sm),
                    )
                    Text(
                        text = "重新生成",
                        style = MaterialTheme.typography.labelLarge,
                        color = MaterialTheme.colorScheme.primary,
                    )
                }
            }
        }
    }
}

/** 用户那一侧：右对齐强调胶囊气泡。 */
@Composable
internal fun UserQuestion(text: String) {
    Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.End) {
        Surface(
            shape = AppShape.large,
            color = starveilExtraColors.chipBackground,
            modifier = Modifier.fillMaxWidth(0.84f).clip(AppShape.large),
        ) {
            Text(
                text = text,
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurface,
                modifier = Modifier.padding(horizontal = Spacing.md, vertical = Spacing.sm),
            )
        }
    }
}

@Composable
internal fun InputBar(state: AssistantUiState, actions: AssistantActions) {
    val canSend = state.input.isNotBlank() && !state.isLoading
    Surface(
        color = starveilExtraColors.surfaceElevated,
        shape = AppShape.extraLarge,
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = Spacing.pageHorizontal, vertical = Spacing.sm),
    ) {
        Row(
            modifier = Modifier.padding(
                start = Spacing.lg,
                end = Spacing.xs,
                top = Spacing.xs,
                bottom = Spacing.xs,
            ),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(Spacing.sm),
        ) {
            BasicTextField(
                value = state.input,
                onValueChange = actions.onInputChange,
                enabled = !state.isLoading,
                textStyle = MaterialTheme.typography.bodyMedium.copy(
                    color = MaterialTheme.colorScheme.onSurface,
                ),
                cursorBrush = SolidColor(MaterialTheme.colorScheme.primary),
                maxLines = 4,
                keyboardOptions = KeyboardOptions(imeAction = ImeAction.Send),
                keyboardActions = KeyboardActions(onSend = { actions.onSend() }),
                modifier = Modifier.weight(1f).padding(vertical = Spacing.sm),
                decorationBox = { innerTextField ->
                    Box(contentAlignment = Alignment.CenterStart) {
                        if (state.input.isEmpty()) {
                            Text(
                                text = if (state.isLoading) {
                                    "AI 正在生成中，点击右侧可停止…"
                                } else {
                                    "描述剧情、演员、心情或想找的剧…"
                                },
                                style = MaterialTheme.typography.bodyMedium,
                                color = starveilExtraColors.textFaint,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                        innerTextField()
                    }
                },
            )
            InputActionButton(
                isLoading = state.isLoading,
                canSend = canSend,
                onSend = actions.onSend,
                onStop = actions.onStop,
            )
        }
    }
}

private enum class InputButtonMode { STOP, SEND, DISABLED }

private data class InputButtonSpec(
    val container: Color,
    val iconTint: Color,
    val icon: ImageVector,
    val label: String,
    val enabled: Boolean,
    val action: () -> Unit,
)

@Composable
private fun InputActionButton(
    isLoading: Boolean,
    canSend: Boolean,
    onSend: () -> Unit,
    onStop: () -> Unit,
) {
    val mode = when {
        isLoading -> InputButtonMode.STOP
        canSend -> InputButtonMode.SEND
        else -> InputButtonMode.DISABLED
    }
    val spec = when (mode) {
        InputButtonMode.STOP -> InputButtonSpec(
            container = MaterialTheme.colorScheme.errorContainer,
            iconTint = MaterialTheme.colorScheme.onErrorContainer,
            icon = PhosphorIcons.Fill.Stop,
            label = "停止生成",
            enabled = true,
            action = onStop,
        )
        InputButtonMode.SEND -> InputButtonSpec(
            container = MaterialTheme.colorScheme.primary,
            iconTint = MaterialTheme.colorScheme.onPrimary,
            icon = PhosphorIcons.Fill.PaperPlaneTilt,
            label = "发送",
            enabled = true,
            action = onSend,
        )
        InputButtonMode.DISABLED -> InputButtonSpec(
            container = starveilExtraColors.chipBackground,
            iconTint = starveilExtraColors.textFaint,
            icon = PhosphorIcons.Fill.PaperPlaneTilt,
            label = "发送",
            enabled = false,
            action = {},
        )
    }
    Surface(
        onClick = spec.action,
        enabled = spec.enabled,
        shape = AppShape.full,
        color = spec.container,
        modifier = Modifier.size(Spacing.controlTight),
    ) {
        Box(contentAlignment = Alignment.Center) {
            Icon(
                imageVector = spec.icon,
                contentDescription = spec.label,
                tint = spec.iconTint,
                modifier = Modifier.size(IconSize.item).mirrorIconInRtl(),
            )
        }
    }
}

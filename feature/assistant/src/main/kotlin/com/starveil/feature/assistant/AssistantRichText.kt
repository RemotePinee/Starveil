package com.starveil.feature.assistant

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import com.adamglin.PhosphorIcons
import com.adamglin.phosphoricons.Regular
import com.adamglin.phosphoricons.regular.Check
import com.adamglin.phosphoricons.regular.Copy
import com.starveil.core.designsystem.component.PlayingBars
import com.starveil.core.designsystem.component.SkeletonBlock
import com.starveil.core.designsystem.interaction.hapticClick
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.AppShape
import com.starveil.core.designsystem.token.Motion
import com.starveil.core.designsystem.token.Spacing
import kotlinx.coroutines.delay

private const val CURSOR_MIN_ALPHA = 0.15f
private const val CURSOR_MAX_ALPHA = 1f
private const val CURSOR_DURATION_MS = Motion.BreathMs / 2
private const val COPIED_RESET_MS = 1600L
private const val SKELETON_COUNT = 3

/**
 * 思考/检索中状态：实时步骤文案 + 横向海报骨架占位，与滑轨结果保持同一视觉节奏。
 */
@Composable
internal fun AssistantThinkingBlock(statusText: String?) {
    Column(verticalArrangement = Arrangement.spacedBy(Spacing.sm)) {
        Row(
            modifier = Modifier.padding(vertical = Spacing.xs),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(Spacing.sm),
        ) {
            PlayingBars(color = MaterialTheme.colorScheme.primary)
            Text(
                text = statusText ?: "正在理解你的描述并检索片库…",
                style = MaterialTheme.typography.bodySmall,
                color = starveilExtraColors.textMuted,
            )
        }
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(Spacing.sm),
        ) {
            repeat(SKELETON_COUNT) {
                AssistantRailCardSkeleton(modifier = Modifier.weight(1f))
            }
        }
    }
}

@Composable
private fun AssistantRailCardSkeleton(modifier: Modifier = Modifier) {
    Surface(
        shape = AppShape.large,
        color = starveilExtraColors.surfaceCard,
        modifier = modifier,
    ) {
        Column(
            modifier = Modifier.padding(Spacing.sm),
            verticalArrangement = Arrangement.spacedBy(Spacing.xs),
        ) {
            SkeletonBlock(
                shape = AppShape.small,
                modifier = Modifier
                    .fillMaxWidth()
                    .aspectRatio(POSTER_ASPECT),
            )
            SkeletonBlock(
                shape = AppShape.extraSmall,
                modifier = Modifier.fillMaxWidth(0.8f).height(Spacing.md),
            )
            SkeletonBlock(
                shape = AppShape.extraSmall,
                modifier = Modifier.fillMaxWidth(0.55f).height(Spacing.sm),
            )
        }
    }
}

/**
 * Agent 回复正文：无边框流式 Markdown 排版（标题/列表/表格/引用/代码块/加粗/片名）+ 闪烁流式光标。
 */
@Composable
internal fun AssistantAnswerCard(
    text: String,
    isStreaming: Boolean,
    resultCount: Int,
) {
    val context = LocalContext.current
    var copied by remember(text) { mutableStateOf(false) }
    LaunchedEffect(copied) {
        if (!copied) return@LaunchedEffect
        delay(COPIED_RESET_MS)
        copied = false
    }
    val cursorAlpha = rememberCursorAlpha(isStreaming)
    val cursorColor = MaterialTheme.colorScheme.primary.copy(alpha = cursorAlpha)
    val blocks = remember(text) { parseMarkdownBlocks(text) }

    Column(
        modifier = Modifier.fillMaxWidth(),
        verticalArrangement = Arrangement.spacedBy(Spacing.sm),
    ) {
        AnswerHeader(
            isStreaming = isStreaming,
            resultCount = resultCount,
            copied = copied,
            onCopy = {
                copyToClipboard(context, text)
                copied = true
            },
        )
        MarkdownBlocksColumn(
            blocks = blocks,
            showCursor = isStreaming,
            cursorColor = cursorColor,
        )
    }
}

@Composable
private fun MarkdownBlocksColumn(
    blocks: List<MdBlock>,
    showCursor: Boolean,
    cursorColor: Color,
) {
    val primary = MaterialTheme.colorScheme.primary
    Column(verticalArrangement = Arrangement.spacedBy(Spacing.sm)) {
        blocks.forEachIndexed { index, block ->
            val tailCursor = showCursor && index == blocks.lastIndex
            when (block) {
                is MdBlock.Heading -> Text(
                    text = buildInlineMarkdown(block.text, primary, cursorColor, tailCursor),
                    style = MaterialTheme.typography.titleSmall.copy(fontWeight = FontWeight.SemiBold),
                    color = MaterialTheme.colorScheme.onBackground,
                )
                is MdBlock.Table -> MarkdownTableBlock(table = block, primary = primary, cursorColor = cursorColor)
                is MdBlock.Code -> MarkdownCodeBlock(code = block.code)
                is MdBlock.Quote -> MarkdownQuoteBlock(block.text, primary, cursorColor, tailCursor)
                is MdBlock.BulletList -> MarkdownListBlock(block, primary, cursorColor, tailCursor)
                is MdBlock.Paragraph -> Text(
                    text = buildInlineMarkdown(block.text, primary, cursorColor, tailCursor),
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onBackground,
                )
            }
        }
    }
}

@Composable
private fun MarkdownListBlock(
    list: MdBlock.BulletList,
    primary: Color,
    cursorColor: Color,
    showCursor: Boolean,
) {
    Column(verticalArrangement = Arrangement.spacedBy(Spacing.xs)) {
        list.items.forEachIndexed { idx, item ->
            val tail = showCursor && idx == list.items.lastIndex
            Row(
                horizontalArrangement = Arrangement.spacedBy(Spacing.sm),
                verticalAlignment = Alignment.Top,
            ) {
                Text(
                    text = if (list.ordered) item.marker else "•",
                    style = MaterialTheme.typography.bodyMedium.copy(
                        fontFamily = if (list.ordered) FontFamily.Monospace else FontFamily.Default,
                        fontWeight = FontWeight.SemiBold,
                    ),
                    color = primary,
                )
                Text(
                    text = buildInlineMarkdown(item.text, primary, cursorColor, tail),
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onBackground,
                    modifier = Modifier.weight(1f),
                )
            }
        }
    }
}

@Composable
private fun MarkdownQuoteBlock(
    text: String,
    primary: Color,
    cursorColor: Color,
    showCursor: Boolean,
) {
    Row(
        modifier = Modifier.fillMaxWidth().height(IntrinsicSize.Min),
        horizontalArrangement = Arrangement.spacedBy(Spacing.sm),
    ) {
        Box(
            modifier = Modifier
                .width(Spacing.xxs)
                .fillMaxHeight()
                .clip(AppShape.full)
                .background(primary),
        )
        Text(
            text = buildInlineMarkdown(text, primary, cursorColor, showCursor),
            style = MaterialTheme.typography.bodySmall,
            color = starveilExtraColors.textMuted,
        )
    }
}

@Composable
private fun MarkdownCodeBlock(code: String) {
    Surface(
        shape = AppShape.medium,
        color = starveilExtraColors.surfaceCard,
        border = BorderStroke(Spacing.hairline, MaterialTheme.colorScheme.outlineVariant),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Text(
            text = code,
            style = MaterialTheme.typography.bodySmall.copy(fontFamily = FontFamily.Monospace),
            color = starveilExtraColors.textMuted,
            modifier = Modifier.horizontalScroll(rememberScrollState()).padding(Spacing.md),
        )
    }
}

@Composable
private fun MarkdownTableBlock(table: MdBlock.Table, primary: Color, cursorColor: Color) {
    Surface(
        shape = AppShape.medium,
        color = starveilExtraColors.surfaceCard,
        border = BorderStroke(Spacing.hairline, MaterialTheme.colorScheme.outlineVariant),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Column(modifier = Modifier.horizontalScroll(rememberScrollState())) {
            TableRow(cells = table.headers, isHeader = true, primary = primary, cursorColor = cursorColor)
            table.rows.forEach { row ->
                HorizontalDivider(thickness = Spacing.hairline, color = MaterialTheme.colorScheme.outlineVariant)
                val padded = List(table.headers.size) { col -> row.getOrElse(col) { "" } }
                TableRow(cells = padded, isHeader = false, primary = primary, cursorColor = cursorColor)
            }
        }
    }
}

@Composable
private fun TableRow(cells: List<String>, isHeader: Boolean, primary: Color, cursorColor: Color) {
    val style = if (isHeader) {
        MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.SemiBold)
    } else {
        MaterialTheme.typography.bodySmall
    }
    Row(
        modifier = Modifier.padding(horizontal = Spacing.md, vertical = Spacing.sm),
        horizontalArrangement = Arrangement.spacedBy(Spacing.lg),
    ) {
        cells.forEach { cell ->
            Text(
                text = buildInlineMarkdown(cell, primary, cursorColor, false),
                style = style,
                color = if (isHeader) MaterialTheme.colorScheme.onSurface else starveilExtraColors.textMuted,
            )
        }
    }
}

@Composable
private fun AnswerHeader(
    isStreaming: Boolean,
    resultCount: Int,
    copied: Boolean,
    onCopy: () -> Unit,
) {
    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(Spacing.sm),
    ) {
        Box(
            modifier = Modifier
                .size(Spacing.sm)
                .clip(AppShape.full)
                .background(MaterialTheme.colorScheme.primary),
        )
        Text(
            text = "Starveil AI",
            style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Medium),
            color = starveilExtraColors.textMuted,
        )
        StatusLabel(isStreaming = isStreaming, resultCount = resultCount)
        Spacer(Modifier.weight(1f))
        if (!isStreaming) {
            CopyButton(copied = copied, onCopy = onCopy)
        }
    }
}

@Composable
private fun CopyButton(copied: Boolean, onCopy: () -> Unit) {
    Row(
        modifier = Modifier
            .clip(AppShape.small)
            .hapticClick(onClickLabel = "复制回答", onClick = onCopy)
            .padding(horizontal = Spacing.sm, vertical = Spacing.xs),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(Spacing.xs),
    ) {
        Icon(
            imageVector = if (copied) PhosphorIcons.Regular.Check else PhosphorIcons.Regular.Copy,
            contentDescription = null,
            tint = if (copied) MaterialTheme.colorScheme.primary else starveilExtraColors.textFaint,
            modifier = Modifier.size(Spacing.md),
        )
        Text(
            text = if (copied) "已复制" else "复制",
            style = MaterialTheme.typography.labelSmall,
            color = if (copied) MaterialTheme.colorScheme.primary else starveilExtraColors.textFaint,
        )
    }
}

@Composable
private fun StatusLabel(isStreaming: Boolean, resultCount: Int) {
    val label = when {
        isStreaming -> "· 生成中"
        resultCount > 0 -> "· 精选 $resultCount 部"
        else -> null
    } ?: return
    Text(
        text = label,
        style = MaterialTheme.typography.labelSmall,
        color = if (isStreaming) MaterialTheme.colorScheme.primary else starveilExtraColors.textFaint,
    )
}

@Composable
private fun rememberCursorAlpha(active: Boolean): Float {
    if (!active) return 0f
    val transition = rememberInfiniteTransition(label = "assistant-cursor")
    val alpha by transition.animateFloat(
        initialValue = CURSOR_MAX_ALPHA,
        targetValue = CURSOR_MIN_ALPHA,
        animationSpec = infiniteRepeatable(
            animation = tween(durationMillis = CURSOR_DURATION_MS, easing = LinearEasing),
            repeatMode = RepeatMode.Reverse,
        ),
        label = "assistant-cursor-alpha",
    )
    return alpha
}

private fun copyToClipboard(context: Context, text: String) {
    val manager = context.getSystemService(ClipboardManager::class.java) ?: return
    manager.setPrimaryClip(ClipData.newPlainText("Starveil AI", text))
}

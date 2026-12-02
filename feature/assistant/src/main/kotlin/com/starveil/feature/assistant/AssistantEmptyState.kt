package com.starveil.feature.assistant

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.MutableTransitionState
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.slideInVertically
import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import com.adamglin.PhosphorIcons
import com.adamglin.phosphoricons.Regular
import com.adamglin.phosphoricons.regular.ArrowUpRight
import com.starveil.core.designsystem.R as DesignR
import com.starveil.core.designsystem.interaction.hapticClick
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.AppShape
import com.starveil.core.designsystem.token.IconSize
import com.starveil.core.designsystem.token.Motion
import com.starveil.core.designsystem.token.Spacing

private data class AssistantExample(
    val tag: String,
    val prompt: String,
    val hint: String,
)

/** 空态示例卡片：点一下直接发送。 */
private val ASSISTANT_EXAMPLES = listOf(
    AssistantExample("高分悬疑", "悬疑", "推理反转 · 口碑佳作"),
    AssistantExample("热播国漫", "修仙", "高燃奇幻 · 热门连载"),
    AssistantExample("下饭喜剧", "喜剧", "轻松解压 · 适合周末"),
    AssistantExample("惊悚精选", "恐怖", "高能刺激 · 深夜片单"),
)

private val CAPABILITIES = listOf("剧情线索", "演员导演", "情绪片单", "相似推荐")

@Composable
internal fun Hint(onAsk: (String) -> Unit) {
    val enter = remember { MutableTransitionState(false).apply { targetState = true } }
    AnimatedVisibility(
        visibleState = enter,
        enter = slideInVertically(
            animationSpec = spring(
                dampingRatio = Motion.SpringDampingRatio,
                stiffness = Motion.SpringStiffness,
            ),
            initialOffsetY = { it / 6 },
        ) + fadeIn(animationSpec = tween(durationMillis = Motion.LongMs)),
    ) {
        HintContent(onAsk)
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun HintContent(onAsk: (String) -> Unit) {
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = Spacing.pageHorizontal, vertical = Spacing.md),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(Spacing.md),
    ) {
        Surface(
            shape = AppShape.full,
            color = starveilExtraColors.onImageSurface,
            modifier = Modifier.size(Spacing.control),
        ) {
            Box(contentAlignment = Alignment.Center, modifier = Modifier.padding(Spacing.md)) {
                Image(
                    painter = painterResource(DesignR.drawable.brand_mark),
                    contentDescription = null,
                    contentScale = ContentScale.Fit,
                    modifier = Modifier.fillMaxSize(),
                )
            }
        }
        Column(
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.spacedBy(Spacing.xs),
        ) {
            Text(
                text = "告诉我你想看什么",
                style = MaterialTheme.typography.headlineSmall,
                color = MaterialTheme.colorScheme.onBackground,
                textAlign = TextAlign.Center,
            )
            Text(
                text = "记住一段模糊剧情、某个导演演员，或当下心情，AI 帮你从片库精准挑片",
                style = MaterialTheme.typography.bodySmall,
                color = starveilExtraColors.textMuted,
                textAlign = TextAlign.Center,
            )
        }
        FlowRow(
            horizontalArrangement = Arrangement.spacedBy(Spacing.xs, Alignment.CenterHorizontally),
            verticalArrangement = Arrangement.spacedBy(Spacing.xs),
        ) {
            CAPABILITIES.forEach { cap ->
                Surface(
                    shape = AppShape.full,
                    color = starveilExtraColors.chipBackground,
                ) {
                    Text(
                        text = cap,
                        style = MaterialTheme.typography.labelSmall,
                        color = starveilExtraColors.textMuted,
                        modifier = Modifier.padding(horizontal = Spacing.sm, vertical = Spacing.xs),
                    )
                }
            }
        }
        ExampleGrid(onAsk = onAsk)
    }
}

@Composable
private fun ExampleGrid(onAsk: (String) -> Unit) {
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .padding(top = Spacing.xs),
        verticalArrangement = Arrangement.spacedBy(Spacing.sm),
    ) {
        Text(
            text = "试试这样问",
            style = MaterialTheme.typography.labelMedium,
            color = starveilExtraColors.textFaint,
        )
        ASSISTANT_EXAMPLES.chunked(2).forEach { rowItems ->
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(Spacing.sm),
            ) {
                rowItems.forEach { item ->
                    ExampleCard(
                        item = item,
                        onClick = { onAsk(item.prompt) },
                        modifier = Modifier.weight(1f),
                    )
                }
            }
        }
    }
}

@Composable
private fun ExampleCard(
    item: AssistantExample,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Surface(
        shape = AppShape.large,
        color = starveilExtraColors.surfaceCard,
        modifier = modifier
            .clip(AppShape.large)
            .hapticClick(onClickLabel = item.prompt, onClick = onClick),
    ) {
        Column(
            modifier = Modifier.padding(Spacing.md),
            verticalArrangement = Arrangement.spacedBy(Spacing.xs),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(
                    text = item.tag,
                    style = MaterialTheme.typography.labelSmall.copy(fontWeight = FontWeight.Medium),
                    color = MaterialTheme.colorScheme.primary,
                )
                Spacer(Modifier.weight(1f))
                Icon(
                    imageVector = PhosphorIcons.Regular.ArrowUpRight,
                    contentDescription = null,
                    tint = starveilExtraColors.textFaint,
                    modifier = Modifier.size(IconSize.sm),
                )
            }
            Text(
                text = item.prompt,
                style = MaterialTheme.typography.bodySmall.copy(fontWeight = FontWeight.Medium),
                color = MaterialTheme.colorScheme.onSurface,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
            Text(
                text = item.hint,
                style = MaterialTheme.typography.labelSmall,
                color = starveilExtraColors.textFaint,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
    }
}

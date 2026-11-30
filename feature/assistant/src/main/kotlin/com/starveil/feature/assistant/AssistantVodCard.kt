package com.starveil.feature.assistant

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.style.TextOverflow
import com.starveil.core.designsystem.component.PosterImage
import com.starveil.core.designsystem.interaction.hapticClick
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.AppShape
import com.starveil.core.designsystem.token.Spacing
import com.starveil.core.model.AssistantCard

/** 海报宽高比：与全站 2:3 一致，不在这里另定一套。 */
private const val POSTER_ASPECT = 2f / 3f

/** 简介最多三行：再长就把卡片撑成详情摘要，用户要看完整内容应该进详情。 */
private const val BLURB_MAX_LINES = 3

/**
 * 助手结果卡（Android variant）。
 *
 * 和全站 VOD 卡分开的只有视觉：数据是 [AssistantCard]、点击由调用方决定跳哪，
 * 卡片本身不查库、不拼文案、不判断可播状态——清晰度/免费权益/实时可播这些只来自
 * 服务端，模型生成的 `reason` 只按纯文本展示，且 rerank 关闭时整行不渲染。
 *
 * 整卡一个点击区，没有独立播放按钮（小屏误触），点击进详情内嵌播放态由 :app 决定。
 */
@Composable
fun AssistantVodCard(
    card: AssistantCard,
    reason: String?,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Row(
        modifier = modifier
            .fillMaxWidth()
            .clip(AppShape.large)
            .background(starveilExtraColors.surfaceCard)
            .hapticClick(onClickLabel = "查看 ${card.name}", onClick = onClick)
            .padding(Spacing.lg),
        horizontalArrangement = Arrangement.spacedBy(Spacing.md),
    ) {
        PosterImage(
            url = card.poster,
            contentDescription = null,
            shape = AppShape.small,
            modifier = Modifier
                .width(Spacing.assistantPosterWidth)
                .aspectRatio(POSTER_ASPECT),
        )
        Column(
            modifier = Modifier.weight(1f),
            verticalArrangement = Arrangement.spacedBy(Spacing.sm),
        ) {
            Text(
                text = card.name,
                style = MaterialTheme.typography.titleMedium,
                color = MaterialTheme.colorScheme.onSurface,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
            val meta = metaLine(card)
            if (meta.isNotEmpty()) {
                Text(
                    text = meta,
                    style = MaterialTheme.typography.bodySmall,
                    color = starveilExtraColors.textMuted,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            card.blurb?.trim()?.takeIf { it.isNotEmpty() }?.let { blurb ->
                Text(
                    text = blurb,
                    style = MaterialTheme.typography.bodyMedium,
                    color = starveilExtraColors.textMuted,
                    maxLines = BLURB_MAX_LINES,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            // 选片理由只在 rerank 开启时由服务端下发；没有就整行不渲染，不占位
            reason?.trim()?.takeIf { it.isNotEmpty() }?.let { text ->
                Text(
                    text = text,
                    style = MaterialTheme.typography.bodySmall,
                    color = starveilExtraColors.textFaint,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
    }
}

/** 「年份 · 地区 · 分类」：空字段直接跳过，不补「未知」。 */
private fun metaLine(card: AssistantCard): String = buildList {
    card.year?.trim()?.takeIf { it.isNotEmpty() }?.let(::add)
    card.area?.trim()?.takeIf { it.isNotEmpty() }?.let(::add)
    card.typeName?.trim()?.takeIf { it.isNotEmpty() }?.let(::add)
}.joinToString(" · ")

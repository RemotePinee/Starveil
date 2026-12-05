package com.starveil.feature.player

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import com.adamglin.PhosphorIcons
import com.adamglin.phosphoricons.Regular
import com.adamglin.phosphoricons.regular.FilmSlate
import coil3.compose.AsyncImage
import com.starveil.core.designsystem.interaction.rememberHapticClick
import com.starveil.core.designsystem.component.StarveilLoading
import com.starveil.core.designsystem.token.AppShape
import com.starveil.core.designsystem.token.IconSize
import com.starveil.core.designsystem.token.Spacing
import com.starveil.core.model.Vod

/** 推荐位 3 列，和独立的相关推荐弹层同一密度。 */
internal const val RECOMMENDATION_COLUMNS = 3

/** 面板里只铺两行：再多就把选集挤没了，用户想看全部可以走独立推荐入口。 */
private const val RECOMMENDATION_LIMIT = 6

/**
 * 裁剪为整行（3 列满行），避免剔除当前剧后末行只剩 1 或 2 张海报留出残缺空位；
 * 仅当总数不足一行（1–2 部）时原样保留，不把仅有的推荐藏空。
 */
internal fun fullRecommendationRows(items: List<Vod>, columns: Int = RECOMMENDATION_COLUMNS): List<Vod> {
    if (columns <= 0 || items.size < columns) return items
    return items.take((items.size / columns) * columns)
}

/**
 * 选集面板最下面的"更多好剧"。数据全部来自 `options.recommendations`，
 * 请求、重试、跳转都通过 options 上抛；本组件不自己发请求，也不编造热度。
 *
 * 加载中沿用全局 [StarveilLoading]；失败保留已有列表，只有一条都没有时才占位。
 */
@Composable
internal fun EpisodeRecommendations(
    options: VerticalPlayOptions,
    modifier: Modifier = Modifier,
    onSelect: (Int) -> Unit = options.onRecommendationClick,
) {
    val hasItems = options.recommendations.isNotEmpty()
    val awaitingResult = options.recommendationsLoading || options.recommendationsError != null
    if (!hasItems && !awaitingResult) return
    Column(
        modifier = modifier.fillMaxWidth(),
        verticalArrangement = Arrangement.spacedBy(Spacing.md),
    ) {
        Text(
            text = "相关推荐",
            style = MaterialTheme.typography.titleMedium,
            fontWeight = FontWeight.SemiBold,
            color = MaterialTheme.colorScheme.onSurface,
            modifier = Modifier.padding(horizontal = Spacing.lg),
        )
        when {
            hasItems -> RecommendationGrid(options.recommendations, onSelect)
            options.recommendationsLoading -> StarveilLoading(
                modifier = Modifier.fillMaxWidth().padding(vertical = Spacing.xl),
                message = "正在加载相关推荐",
            )
            else -> RecommendationNotice(
                message = options.recommendationsError ?: "暂无相关推荐",
                onRetry = options.onRecommendationsRetry,
            )
        }
    }
}

@Composable
private fun RecommendationGrid(items: List<Vod>, onSelect: (Int) -> Unit) {
    val aligned = fullRecommendationRows(items.take(RECOMMENDATION_LIMIT), RECOMMENDATION_COLUMNS)
    Column(
        modifier = Modifier.fillMaxWidth().padding(horizontal = Spacing.lg),
        verticalArrangement = Arrangement.spacedBy(Spacing.md),
    ) {
        aligned.chunked(RECOMMENDATION_COLUMNS).forEach { rowItems ->
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(Spacing.sm),
            ) {
                rowItems.forEach { vod ->
                    RecommendationPoster(vod, onSelect, Modifier.weight(1f))
                }
                repeat(RECOMMENDATION_COLUMNS - rowItems.size) {
                    Spacer(Modifier.weight(1f))
                }
            }
        }
    }
}

@Composable
private fun RecommendationPoster(vod: Vod, onSelect: (Int) -> Unit, modifier: Modifier) {
    Column(
        modifier = modifier.clip(AppShape.small).verticalPress(onClick = rememberHapticClick({ onSelect(vod.id) })),
        verticalArrangement = Arrangement.spacedBy(Spacing.xs),
    ) {
        Box(
            modifier = Modifier.fillMaxWidth().aspectRatio(2f / 3f).clip(AppShape.small)
                .background(MaterialTheme.colorScheme.surfaceContainer),
            contentAlignment = Alignment.Center,
        ) {
            Icon(
                imageVector = PhosphorIcons.Regular.FilmSlate,
                contentDescription = null,
                tint = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.size(IconSize.lg),
            )
            if (!vod.poster.isNullOrBlank()) {
                AsyncImage(
                    model = vod.poster,
                    contentDescription = null,
                    contentScale = ContentScale.Crop,
                    modifier = Modifier.matchParentSize(),
                )
            }
        }
        Text(
            text = vod.name,
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurface,
            maxLines = 2,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

@Composable
private fun RecommendationNotice(message: String, onRetry: () -> Unit) {
    Column(
        modifier = Modifier.fillMaxWidth().padding(horizontal = Spacing.lg),
        verticalArrangement = Arrangement.spacedBy(Spacing.sm),
    ) {
        Text(
            text = message,
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        TextButton(onClick = onRetry) { Text("重新加载") }
    }
}

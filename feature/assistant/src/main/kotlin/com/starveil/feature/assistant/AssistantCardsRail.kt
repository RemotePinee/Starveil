package com.starveil.feature.assistant

import androidx.compose.foundation.gestures.snapping.rememberSnapFlingBehavior
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import com.adamglin.PhosphorIcons
import com.adamglin.phosphoricons.Fill
import com.adamglin.phosphoricons.fill.Star
import com.starveil.core.designsystem.component.PosterImage
import com.starveil.core.designsystem.interaction.hapticClick
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.AppShape
import com.starveil.core.designsystem.token.Spacing
import com.starveil.core.model.AssistantCard
import com.starveil.core.model.AssistantCardAvailability

internal const val POSTER_ASPECT = 2f / 3f
internal const val REASON_MAX_LINES = 2

/**
 * 自适应片单容器：
 * - 单部结果：横版聚焦卡；
 * - ≥2 部结果：横向吸顶海报滑轨（一屏横扫 2.5 部，告别竖排拉长对话框）。
 */
@Composable
internal fun AssistantCardsRail(
    cards: List<AssistantCard>,
    wishlistHits: Map<String, Int>,
    onCardClick: (AssistantCard, Int) -> Unit,
    onWishlistClick: (AssistantCard) -> Unit,
) {
    if (cards.isEmpty()) return
    if (cards.size == 1) {
        SingleCardSpotlight(
            card = cards.first(),
            wishlistHits = wishlistHits,
            onCardClick = { onCardClick(cards.first(), 1) },
            onWishlistClick = { onWishlistClick(cards.first()) },
        )
        return
    }
    val listState = rememberLazyListState()
    Column(verticalArrangement = Arrangement.spacedBy(Spacing.xs)) {
        Text(
            text = "左右滑动查看 · 共 ${cards.size} 部",
            style = MaterialTheme.typography.labelSmall,
            color = starveilExtraColors.textFaint,
        )
        LazyRow(
            state = listState,
            flingBehavior = rememberSnapFlingBehavior(lazyListState = listState),
            contentPadding = PaddingValues(end = Spacing.md),
            horizontalArrangement = Arrangement.spacedBy(Spacing.sm),
            modifier = Modifier.fillMaxWidth(),
        ) {
            itemsIndexed(
                items = cards,
                key = { idx, c -> if (c.vodId > 0) "vod-${c.vodId}" else "u-${c.name}-$idx" },
            ) { index, card ->
                val cardWidth = Spacing.assistantPosterWidth + Spacing.xxl * 2
                if (card.availability == AssistantCardAvailability.UNLISTED) {
                    UnlistedVodCard(
                        card = card,
                        hits = wishlistHits[card.name.trim()],
                        onWishlistClick = { onWishlistClick(card) },
                        modifier = Modifier.width(cardWidth),
                    )
                } else {
                    PosterSlideCard(
                        card = card,
                        rank = index + 1,
                        onClick = { onCardClick(card, index + 1) },
                        modifier = Modifier.width(cardWidth),
                    )
                }
            }
        }
    }
}

@Composable
private fun SingleCardSpotlight(
    card: AssistantCard,
    wishlistHits: Map<String, Int>,
    onCardClick: () -> Unit,
    onWishlistClick: () -> Unit,
) {
    if (card.availability == AssistantCardAvailability.UNLISTED) {
        UnlistedVodCard(
            card = card,
            hits = wishlistHits[card.name.trim()],
            onWishlistClick = onWishlistClick,
        )
    } else {
        AssistantVodCard(
            card = card,
            reason = card.reason,
            rank = 1,
            onClick = onCardClick,
        )
    }
}

@Composable
private fun PosterSlideCard(
    card: AssistantCard,
    rank: Int,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Surface(
        shape = AppShape.large,
        color = starveilExtraColors.surfaceCard,
        modifier = modifier
            .clip(AppShape.large)
            .hapticClick(onClickLabel = "查看 ${card.name}", onClick = onClick),
    ) {
        Column {
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .aspectRatio(POSTER_ASPECT),
            ) {
                PosterImage(
                    url = card.poster,
                    contentDescription = null,
                    shape = AppShape.small,
                    modifier = Modifier.matchParentSize(),
                )
                RankAndTypeBadges(rank = rank, isShortPlay = card.isShortPlay)
                ScoreOverlay(scoreText = card.score)
            }
            PosterSlideMeta(card = card)
        }
    }
}

@Composable
private fun PosterSlideMeta(card: AssistantCard) {
    Column(
        modifier = Modifier.padding(Spacing.sm),
        verticalArrangement = Arrangement.spacedBy(Spacing.xxs),
    ) {
        Text(
            text = card.name,
            style = MaterialTheme.typography.titleSmall.copy(fontWeight = FontWeight.SemiBold),
            color = MaterialTheme.colorScheme.onSurface,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
        val meta = assistantMetaLine(card)
        if (meta.isNotEmpty()) {
            Text(
                text = meta,
                style = MaterialTheme.typography.labelSmall,
                color = starveilExtraColors.textFaint,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
        val desc = card.reason?.trim()?.takeIf { it.isNotEmpty() }
            ?: card.blurb?.trim()?.takeIf { it.isNotEmpty() }
        if (desc != null) {
            Text(
                text = desc,
                style = MaterialTheme.typography.bodySmall,
                color = starveilExtraColors.textMuted,
                maxLines = REASON_MAX_LINES,
                overflow = TextOverflow.Ellipsis,
            )
        }
    }
}

@Composable
internal fun BoxScope.RankAndTypeBadges(
    rank: Int?,
    isShortPlay: Boolean,
) {
    if (rank != null) {
        Surface(
            shape = AppShape.extraSmall,
            color = starveilExtraColors.playerControlBackground,
            modifier = Modifier
                .align(Alignment.TopStart)
                .padding(Spacing.xs),
        ) {
            Text(
                text = rank.toString().padStart(2, '0'),
                style = MaterialTheme.typography.labelSmall.copy(fontWeight = FontWeight.Bold),
                color = starveilExtraColors.onImage,
                modifier = Modifier.padding(horizontal = Spacing.xs, vertical = Spacing.xxs),
            )
        }
    }
    if (isShortPlay) {
        Surface(
            shape = AppShape.extraSmall,
            color = starveilExtraColors.playerControlBackground,
            modifier = Modifier
                .align(Alignment.TopEnd)
                .padding(Spacing.xs),
        ) {
            Text(
                text = "短剧",
                style = MaterialTheme.typography.labelSmall.copy(fontWeight = FontWeight.Medium),
                color = MaterialTheme.colorScheme.primary,
                modifier = Modifier.padding(horizontal = Spacing.xs, vertical = Spacing.xxs),
            )
        }
    }
}

@Composable
internal fun BoxScope.ScoreOverlay(scoreText: String?) {
    val score = scoreText?.trim()?.takeIf {
        it.isNotEmpty() && (it.toDoubleOrNull() ?: 0.0) > 0.0
    } ?: return
    Surface(
        shape = AppShape.extraSmall,
        color = starveilExtraColors.onImageSurface,
        modifier = Modifier
            .align(Alignment.BottomEnd)
            .padding(Spacing.xs),
    ) {
        Row(
            modifier = Modifier.padding(horizontal = Spacing.xs, vertical = Spacing.xxs),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(Spacing.xxs),
        ) {
            Icon(
                imageVector = PhosphorIcons.Fill.Star,
                contentDescription = null,
                tint = starveilExtraColors.brandGold,
                modifier = Modifier.size(Spacing.md),
            )
            Text(
                text = score,
                style = MaterialTheme.typography.labelSmall.copy(fontWeight = FontWeight.Bold),
                color = starveilExtraColors.brandGold,
            )
        }
    }
}

internal fun assistantMetaLine(card: AssistantCard): String = buildList {
    card.year?.trim()?.takeIf { it.isNotEmpty() }?.let(::add)
    card.area?.trim()?.takeIf { it.isNotEmpty() }?.let(::add)
    card.typeName?.trim()?.takeIf { it.isNotEmpty() }?.let(::add)
}.joinToString(" · ")

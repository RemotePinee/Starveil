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
 * 自适应片单容器：清晰区分「站内已收录」与「暂未收录（可求片）」两组：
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
    val (unlisted, playable) = cards.partition { it.availability == AssistantCardAvailability.UNLISTED }
    Column(verticalArrangement = Arrangement.spacedBy(Spacing.sm)) {
        if (playable.isNotEmpty()) {
            PlayableCardsGroup(cards = playable, onCardClick = onCardClick)
        }
        if (unlisted.isNotEmpty()) {
            UnlistedCardsGroup(cards = unlisted, wishlistHits = wishlistHits, onWishlistClick = onWishlistClick)
        }
    }
}

@Composable
private fun PlayableCardsGroup(
    cards: List<AssistantCard>,
    onCardClick: (AssistantCard, Int) -> Unit,
) {
    Column(verticalArrangement = Arrangement.spacedBy(Spacing.xs)) {
        Text(
            text = "站内已收录 · ${cards.size} 部可看",
            style = MaterialTheme.typography.labelSmall,
            fontWeight = FontWeight.SemiBold,
            color = MaterialTheme.colorScheme.primary,
        )
        if (cards.size == 1) {
            AssistantVodCard(
                card = cards.first(),
                reason = cards.first().reason,
                rank = 1,
                onClick = { onCardClick(cards.first(), 1) },
            )
        } else {
            val listState = rememberLazyListState()
            val cardWidth = Spacing.assistantPosterWidth + Spacing.xxl * 2
            LazyRow(
                state = listState,
                flingBehavior = rememberSnapFlingBehavior(lazyListState = listState),
                contentPadding = PaddingValues(end = Spacing.md),
                horizontalArrangement = Arrangement.spacedBy(Spacing.sm),
                modifier = Modifier.fillMaxWidth(),
            ) {
                itemsIndexed(items = cards, key = { idx, c -> "vod-${c.vodId}-$idx" }) { index, card ->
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
private fun UnlistedCardsGroup(
    cards: List<AssistantCard>,
    wishlistHits: Map<String, Int>,
    onWishlistClick: (AssistantCard) -> Unit,
) {
    Column(verticalArrangement = Arrangement.spacedBy(Spacing.xs)) {
        Text(
            text = "暂未收录 · ${cards.size} 部可求片",
            style = MaterialTheme.typography.labelSmall,
            fontWeight = FontWeight.SemiBold,
            color = starveilExtraColors.textMuted,
        )
        if (cards.size == 1) {
            val first = cards.first()
            UnlistedVodCard(
                card = first,
                hits = wishlistHits[first.name.trim()],
                onWishlistClick = { onWishlistClick(first) },
            )
        } else {
            val listState = rememberLazyListState()
            val cardWidth = Spacing.assistantPosterWidth + Spacing.xxl * 2
            LazyRow(
                state = listState,
                flingBehavior = rememberSnapFlingBehavior(lazyListState = listState),
                contentPadding = PaddingValues(end = Spacing.md),
                horizontalArrangement = Arrangement.spacedBy(Spacing.sm),
                modifier = Modifier.fillMaxWidth(),
            ) {
                itemsIndexed(items = cards, key = { idx, c -> "u-${c.name}-$idx" }) { _, card ->
                    UnlistedVodCard(
                        card = card,
                        hits = wishlistHits[card.name.trim()],
                        onWishlistClick = { onWishlistClick(card) },
                        modifier = Modifier.width(cardWidth),
                    )
                }
            }
        }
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

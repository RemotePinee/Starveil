package com.starveil.feature.assistant

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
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
import com.adamglin.phosphoricons.Regular
import com.adamglin.phosphoricons.fill.Play
import com.adamglin.phosphoricons.regular.BookmarkSimple
import com.adamglin.phosphoricons.regular.CaretRight
import com.adamglin.phosphoricons.regular.Check
import com.adamglin.phosphoricons.regular.FilmSlate
import com.starveil.core.designsystem.component.PosterImage
import com.starveil.core.designsystem.interaction.hapticClick
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.AppShape
import com.starveil.core.designsystem.token.IconSize
import com.starveil.core.designsystem.token.Spacing
import com.starveil.core.model.AssistantCard

private const val BLURB_MAX_LINES = 2
private const val UNLISTED_REASON_MAX_LINES = 3

/** 未收录推荐卡片：支持“求片收录”登记与热力反馈。 */
@Composable
internal fun UnlistedVodCard(
    card: AssistantCard,
    hits: Int?,
    onWishlistClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Surface(
        shape = AppShape.large,
        color = starveilExtraColors.surfaceCard,
        border = BorderStroke(Spacing.hairline, MaterialTheme.colorScheme.outlineVariant),
        modifier = modifier.fillMaxWidth(),
    ) {
        Column(
            modifier = Modifier.padding(Spacing.md),
            verticalArrangement = Arrangement.spacedBy(Spacing.sm),
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(Spacing.xs),
            ) {
                Icon(
                    imageVector = PhosphorIcons.Regular.FilmSlate,
                    contentDescription = null,
                    tint = starveilExtraColors.textMuted,
                    modifier = Modifier.size(IconSize.sm),
                )
                Text(
                    text = "片库暂未收录",
                    style = MaterialTheme.typography.labelSmall,
                    color = starveilExtraColors.textMuted,
                )
            }
            Text(
                text = card.name,
                style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.SemiBold),
                color = MaterialTheme.colorScheme.onSurface,
                maxLines = 2,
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
            card.reason?.trim()?.takeIf { it.isNotEmpty() }?.let { reason ->
                Text(
                    text = reason,
                    style = MaterialTheme.typography.bodySmall,
                    color = starveilExtraColors.textMuted,
                    maxLines = UNLISTED_REASON_MAX_LINES,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            WishlistButton(hits = hits, onClick = onWishlistClick)
        }
    }
}

@Composable
private fun WishlistButton(hits: Int?, onClick: () -> Unit) {
    val recorded = hits != null
    val containerColor = if (recorded) {
        MaterialTheme.colorScheme.primaryContainer
    } else {
        starveilExtraColors.chipBackground
    }
    val contentColor = if (recorded) {
        MaterialTheme.colorScheme.onPrimaryContainer
    } else {
        MaterialTheme.colorScheme.onSurface
    }
    Surface(
        onClick = { if (!recorded) onClick() },
        enabled = !recorded,
        shape = AppShape.medium,
        color = containerColor,
        modifier = Modifier.fillMaxWidth(),
    ) {
        Row(
            modifier = Modifier.padding(horizontal = Spacing.md, vertical = Spacing.sm),
            horizontalArrangement = Arrangement.Center,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Icon(
                imageVector = if (recorded) PhosphorIcons.Regular.Check else PhosphorIcons.Regular.BookmarkSimple,
                contentDescription = null,
                tint = contentColor,
                modifier = Modifier.size(IconSize.sm),
            )
            Spacer(Modifier.width(Spacing.xs))
            Text(
                text = if (recorded) "已求片（${hits}人）" else "求片收录",
                style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Medium),
                color = contentColor,
            )
        }
    }
}

/** 单条命中时的横版聚焦卡。 */
@Composable
fun AssistantVodCard(
    card: AssistantCard,
    reason: String?,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    rank: Int? = null,
) {
    Surface(
        shape = AppShape.large,
        color = starveilExtraColors.surfaceCard,
        modifier = modifier
            .fillMaxWidth()
            .clip(AppShape.large)
            .hapticClick(onClickLabel = "查看 ${card.name}", onClick = onClick),
    ) {
        Row(
            modifier = Modifier.padding(Spacing.md),
            horizontalArrangement = Arrangement.spacedBy(Spacing.md),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Box(
                modifier = Modifier
                    .width(Spacing.xxl * 2)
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
            SpotlightMetaColumn(
                card = card,
                reason = reason,
                modifier = Modifier.weight(1f),
            )
            CardTrailingCue(playable = card.playTarget != null || card.isShortPlay)
        }
    }
}

@Composable
private fun SpotlightMetaColumn(
    card: AssistantCard,
    reason: String?,
    modifier: Modifier = Modifier,
) {
    Column(
        modifier = modifier,
        verticalArrangement = Arrangement.spacedBy(Spacing.xs),
    ) {
        Text(
            text = card.name,
            style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.SemiBold),
            color = MaterialTheme.colorScheme.onSurface,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
        val meta = assistantMetaLine(card)
        if (meta.isNotEmpty()) {
            Text(
                text = meta,
                style = MaterialTheme.typography.bodySmall,
                color = starveilExtraColors.textFaint,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
        card.blurb?.trim()?.takeIf { it.isNotEmpty() }?.let { blurb ->
            Text(
                text = blurb,
                style = MaterialTheme.typography.bodySmall,
                color = starveilExtraColors.textMuted,
                maxLines = BLURB_MAX_LINES,
                overflow = TextOverflow.Ellipsis,
            )
        }
        reason?.trim()?.takeIf { it.isNotEmpty() }?.let { text ->
            ReasonCallout(reason = text)
        }
    }
}

@Composable
private fun CardTrailingCue(playable: Boolean) {
    if (playable) {
        Surface(
            shape = AppShape.full,
            color = starveilExtraColors.chipBackground,
            modifier = Modifier.size(Spacing.controlTight),
        ) {
            Box(contentAlignment = Alignment.Center) {
                Icon(
                    imageVector = PhosphorIcons.Fill.Play,
                    contentDescription = null,
                    tint = MaterialTheme.colorScheme.onSurface,
                    modifier = Modifier.size(IconSize.sm),
                )
            }
        }
    } else {
        Icon(
            imageVector = PhosphorIcons.Regular.CaretRight,
            contentDescription = null,
            tint = starveilExtraColors.textFaint,
            modifier = Modifier.size(IconSize.sm),
        )
    }
}

@Composable
private fun ReasonCallout(reason: String) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .height(IntrinsicSize.Min)
            .padding(top = Spacing.xxs),
        horizontalArrangement = Arrangement.spacedBy(Spacing.sm),
    ) {
        Box(
            modifier = Modifier
                .width(Spacing.xxs)
                .fillMaxHeight()
                .clip(AppShape.full)
                .background(MaterialTheme.colorScheme.primary),
        )
        Text(
            text = reason,
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurface,
            maxLines = REASON_MAX_LINES,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

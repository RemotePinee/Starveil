package com.starveil.feature.player

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInVertically
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import com.adamglin.PhosphorIcons
import com.adamglin.phosphoricons.Fill
import com.adamglin.phosphoricons.fill.Coins
import com.adamglin.phosphoricons.fill.Crown
import com.adamglin.phosphoricons.fill.PlayCircle
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.AppShape
import com.starveil.core.designsystem.token.IconSize
import com.starveil.core.designsystem.token.Motion
import com.starveil.core.designsystem.token.Spacing
import com.starveil.core.model.TrySeeCopy
import kotlin.math.roundToInt

/**
 * 付费墙浮层：常驻在树上，靠 [AnimatedVisibility] 淡入 + 轻微上移入场。
 */
@Composable
internal fun PlayerBlockedOverlay(visible: Boolean, ui: BlockedUi, modifier: Modifier = Modifier) {
    val risePx = with(LocalDensity.current) { Spacing.sm.toPx().roundToInt() }
    AnimatedVisibility(
        visible = visible,
        enter = fadeIn(tween(Motion.MediumMs, easing = Motion.standard)) +
            slideInVertically(tween(Motion.MediumMs, easing = Motion.standard)) { risePx },
        exit = fadeOut(tween(Motion.ShortMs, easing = Motion.standard)),
        modifier = modifier,
    ) {
        BlockedOverlay(ui = ui, modifier = Modifier.fillMaxSize())
    }
}

/** 试看拦截的参数包，避免 Composable 超过 5 个参数。 */
internal data class BlockedUi(
    val notice: String,
    val unlock: UnlockOptions,
    val onUpgrade: () -> Unit,
    val onBuy: () -> Unit,
    val onWatchAd: () -> Unit,
)

/**
 * 试看拦截：标题 + 说明 + 出口选项卡。
 */
@Composable
private fun BlockedOverlay(ui: BlockedUi, modifier: Modifier = Modifier) {
    val cards = listOfNotNull(
        if (ui.unlock.canUpgrade) {
            UnlockCardSpec(
                title = ACTION_UPGRADE,
                subtitle = ACTION_UPGRADE_SUB,
                icon = PhosphorIcons.Fill.Crown,
                onClick = ui.onUpgrade,
            ).apply { primary = true }
        } else {
            null
        },
        if (ui.unlock.canRedeemPoints) {
            UnlockCardSpec(
                title = pointsUnlockTitle(ui.unlock.pointsPrice),
                subtitle = POINTS_ACTION,
                icon = PhosphorIcons.Fill.Coins,
                onClick = ui.onBuy,
            )
        } else {
            null
        },
        if (ui.unlock.canWatchAd) {
            UnlockCardSpec(
                title = ACTION_WATCH_AD,
                subtitle = ACTION_WATCH_AD_SUB,
                icon = PhosphorIcons.Fill.PlayCircle,
                onClick = ui.onWatchAd,
            )
        } else {
            null
        },
    )
    OverlayScaffold(modifier) {
        Surface(
            shape = AppShape.large,
            color = MaterialTheme.colorScheme.surfaceContainerHigh,
            modifier = Modifier.fillMaxWidth(),
        ) {
            Column(
                modifier = Modifier.padding(horizontal = Spacing.lg, vertical = Spacing.lg),
                horizontalAlignment = Alignment.CenterHorizontally,
            ) {
                Text(
                    text = TrySeeCopy.TITLE,
                    style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.Bold),
                    color = MaterialTheme.colorScheme.onSurface,
                    textAlign = TextAlign.Center,
                )
                Spacer(Modifier.height(Spacing.xxs))
                Text(
                    text = noticeOf(ui),
                    style = MaterialTheme.typography.bodySmall,
                    color = starveilExtraColors.textMuted,
                    textAlign = TextAlign.Center,
                )
                Spacer(Modifier.height(Spacing.md))
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(Spacing.sm),
                ) {
                    val showSubtitle = cards.size <= CARDS_WITH_SUBTITLE
                    cards.forEach { card ->
                        UnlockOptionCard(
                            spec = card,
                            showSubtitle = showSubtitle,
                            modifier = Modifier.weight(1f),
                        )
                    }
                }
            }
        }
    }
}

/** 一张出口卡的内容。构造参数不超过 4 个以满足 detekt。 */
private class UnlockCardSpec(
    val title: String,
    val subtitle: String,
    val icon: ImageVector,
    val onClick: () -> Unit,
) {
    var primary: Boolean = false
}

/**
 * 出口卡：图标在上、主文案与副文案在下，整块可点。
 */
@Composable
private fun UnlockOptionCard(
    spec: UnlockCardSpec,
    showSubtitle: Boolean,
    modifier: Modifier = Modifier,
) {
    val container = if (spec.primary) {
        MaterialTheme.colorScheme.primaryContainer
    } else {
        MaterialTheme.colorScheme.surfaceContainerHighest
    }
    val borderColor = if (spec.primary) {
        MaterialTheme.colorScheme.primary
    } else {
        MaterialTheme.colorScheme.outlineVariant
    }
    val contentColor = if (spec.primary) {
        MaterialTheme.colorScheme.onPrimaryContainer
    } else {
        MaterialTheme.colorScheme.onSurface
    }
    Surface(
        shape = AppShape.medium,
        color = container,
        border = BorderStroke(Spacing.hairline, borderColor),
        // 先 clip 再 clickable：不裁的话水波纹是整块矩形，压在圆角卡上会露出四个直角
        modifier = modifier.clip(AppShape.medium).clickable(onClick = spec.onClick),

    ) {
        Column(
            modifier = Modifier.padding(horizontal = Spacing.sm, vertical = Spacing.md),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Icon(
                imageVector = spec.icon,
                contentDescription = null,
                tint = if (spec.primary) {
                    MaterialTheme.colorScheme.primary
                } else {
                    starveilExtraColors.textMuted
                },
                modifier = Modifier.size(IconSize.item),
            )
            Spacer(Modifier.height(Spacing.xs))
            Text(
                text = spec.title,
                style = MaterialTheme.typography.labelLarge,
                color = contentColor,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            if (showSubtitle) {
                Text(
                    text = spec.subtitle,
                    style = MaterialTheme.typography.labelSmall,
                    color = if (spec.primary) {
                        MaterialTheme.colorScheme.onPrimaryContainer
                    } else {
                        starveilExtraColors.textMuted
                    },
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
    }
}

private const val CARDS_WITH_SUBTITLE = 2
private fun noticeOf(ui: BlockedUi): String = ui.notice.ifBlank { TrySeeCopy.HINT }
private const val ACTION_UPGRADE = "开通会员"
private const val ACTION_UPGRADE_SUB = "全站畅看"
private const val ACTION_WATCH_AD = "看广告"
private const val ACTION_WATCH_AD_SUB = "免费解锁"

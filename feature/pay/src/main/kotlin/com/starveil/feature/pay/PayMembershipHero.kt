package com.starveil.feature.pay

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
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
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import com.adamglin.PhosphorIcons
import com.adamglin.phosphoricons.Fill
import com.adamglin.phosphoricons.Regular
import com.adamglin.phosphoricons.fill.Crown
import com.adamglin.phosphoricons.regular.ChatCircle
import com.adamglin.phosphoricons.regular.FilmStrip
import com.adamglin.phosphoricons.regular.Star
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.AppShape
import com.starveil.core.designsystem.token.IconSize
import com.starveil.core.designsystem.token.Spacing

/**
 * 会员页头卡：一块渐变面板，讲清三件事——「你是不是会员」「还剩多久」「会员值什么」。
 *
 * 版式与上一版不同：
 * - 标题与状态收成左侧一组，右侧是一枚金色皇冠徽记，眼睛先落在身份上；
 * - 权益从三行文字列表改成 2×2 的图标格子，四条权益一眼扫完，不再像一段说明文；
 * - 状态用一枚胶囊标出（未登录 / 未开通 / 有效期），比一行灰色小字更像"凭证"。
 *
 * 状态文案与判定全部来自 [PayUiState.memberStatusLabel] / [PayUiState.isMember]
 * （即 `MembershipStatus`），本文件不读时间、不猜默认值。
 *
 * 权益文案写死在展示层：后端 `v1.user/detail` 没有权益字段也没有权益接口，
 * 在状态里造一个 `benefits` 只会让 UI 以为真有数据源。
 */
@Composable
internal fun PayMembershipHero(state: PayUiState) {
    Surface(
        shape = AppShape.extraLarge,
        color = starveilExtraColors.surfaceCard,
        modifier = Modifier.fillMaxWidth(),
    ) {
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .background(heroBrush()),
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(Spacing.lg),
                verticalArrangement = Arrangement.spacedBy(Spacing.md),
            ) {
                HeroIdentity(state = state)
                BenefitGrid()
            }
        }
    }
}

/** 身份区：左标题 + 状态胶囊，右侧金色皇冠徽记。 */
@Composable
private fun HeroIdentity(state: PayUiState) {
    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(Spacing.md),
    ) {
        Column(
            modifier = Modifier.weight(WEIGHT_FULL),
            verticalArrangement = Arrangement.spacedBy(Spacing.sm),
        ) {
            Text(
                text = HERO_TITLE,
                style = MaterialTheme.typography.headlineSmall,
                fontWeight = FontWeight.Bold,
                color = starveilExtraColors.brandGold,
                maxLines = 1,
            )
            StatusChip(text = state.memberStatusLabel, active = state.isMember)
        }
        CrownMark()
    }
}

/**
 * 状态胶囊：会员是金底金字，非会员是中性底。
 *
 * 用 `AppShape.full` 与 `brandGold` 描边，和页面里其它圆角卡片（16dp）区分开——
 * 它是"凭证"而不是"卡片"。
 */
@Composable
private fun StatusChip(text: String, active: Boolean) {
    val content = if (active) starveilExtraColors.brandGold else starveilExtraColors.textMuted
    Row(
        modifier = Modifier
            .clip(AppShape.full)
            .background(
                if (active) {
                    starveilExtraColors.brandGold.copy(alpha = CHIP_GOLD_ALPHA)
                } else {
                    starveilExtraColors.chipBackground
                },
            )
            .padding(horizontal = Spacing.md, vertical = Spacing.xs),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(Spacing.xs),
    ) {
        Box(
            modifier = Modifier
                .size(Spacing.sm)
                .clip(AppShape.full)
                .background(content),
        )
        Text(
            text = text,
            style = MaterialTheme.typography.labelMedium,
            color = content,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

/** 右侧皇冠徽记：圆底 + 金色实心皇冠，整张头卡唯一的装饰。 */
@Composable
private fun CrownMark() {
    Box(
        modifier = Modifier
            .size(ICON_BADGE)
            .clip(AppShape.full)
            .background(starveilExtraColors.brandGold.copy(alpha = BADGE_GOLD_ALPHA)),
        contentAlignment = Alignment.Center,
    ) {
        Icon(
            imageVector = PhosphorIcons.Fill.Crown,
            contentDescription = null,
            tint = starveilExtraColors.brandGold,
            modifier = Modifier.size(IconSize.lg),
        )
    }
}

/** 权益区：2×2 等宽格子，每格一枚图标 + 一行文案。 */
@Composable
private fun BenefitGrid() {
    Column(verticalArrangement = Arrangement.spacedBy(Spacing.sm)) {
        Spacer(modifier = Modifier.height(Spacing.hairline))
        MEMBER_BENEFITS.chunked(BENEFITS_PER_ROW).forEach { rowBenefits ->
            Row(horizontalArrangement = Arrangement.spacedBy(Spacing.sm)) {
                rowBenefits.forEach { benefit ->
                    BenefitTile(benefit = benefit, modifier = Modifier.weight(1f))
                }
                repeat(BENEFITS_PER_ROW - rowBenefits.size) {
                    Spacer(modifier = Modifier.weight(1f))
                }
            }
        }
    }
}

@Composable
private fun BenefitTile(benefit: MemberBenefit, modifier: Modifier = Modifier) {
    Row(
        modifier = modifier
            .clip(AppShape.medium)
            .background(starveilExtraColors.chipBackground)
            .padding(horizontal = Spacing.sm, vertical = Spacing.sm),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(Spacing.xs),
    ) {
        Icon(
            imageVector = benefit.icon,
            contentDescription = null,
            tint = starveilExtraColors.brandGold,
            modifier = Modifier.size(IconSize.sm),
        )
        Text(
            text = benefit.label,
            style = MaterialTheme.typography.labelMedium,
            color = starveilExtraColors.textMuted,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

/**
 * 头卡底色：左上角一团会员金薄雾，向右下收干净。
 *
 * 用对角渐变而不是整块平铺金色：金色只做"光"，文字仍是浅色，
 * 深色卡面上不至于出现一整块土黄。
 */
@Composable
private fun heroBrush(): Brush = Brush.linearGradient(
    0f to starveilExtraColors.brandGold.copy(alpha = GOLD_WASH_ALPHA),
    GOLD_WASH_STOP to starveilExtraColors.surfaceElevated,
    1f to starveilExtraColors.surfaceCard,
)

/** 一条权益：图标 + 短文案（两列布局里一行放得下）。 */
private data class MemberBenefit(val icon: ImageVector, val label: String)

private const val HERO_TITLE = "Starveil 会员"
private const val CHIP_GOLD_ALPHA = 0.16f
private const val BADGE_GOLD_ALPHA = 0.14f
private const val GOLD_WASH_ALPHA = 0.26f
private const val GOLD_WASH_STOP = 0.42f
private const val WEIGHT_FULL = 1f
private const val BENEFITS_PER_ROW = 2

/** 皇冠徽记直径：比页面最大图标大一档，保证它是头卡的视觉锚点。 */
private val ICON_BADGE = IconSize.xl + Spacing.md

private val MEMBER_BENEFITS = listOf(
    MemberBenefit(PhosphorIcons.Regular.FilmStrip, "会员专区免费看"),
    MemberBenefit(PhosphorIcons.Regular.Star, "高清 · 全站无广告"),
    MemberBenefit(PhosphorIcons.Fill.Crown, "新片抢先看"),
    MemberBenefit(PhosphorIcons.Regular.ChatCircle, "专属客服"),
)

package com.starveil.feature.pay

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.AppShape
import com.starveil.core.designsystem.token.Spacing
import com.starveil.core.model.PayPlan

/**
 * 套餐区：三列等宽卡片，一屏内选完。
 *
 * 与上一版的差别（都是视觉层面的）：
 * - 每张卡顶部留一条固定的「角标位」，最划算的那档打「推荐」，其余留白，卡片高度一致；
 * - 价格是卡片的视觉主体：¥ 小一档、金额大一档、日均价压在最底；
 * - 选中不再只是变底色，而是**加粗描边 + 角标翻成实心「已选」**，扫一眼就知道选了哪档。
 *
 * 「最划算」按 `单价 / 天数` 取最小，不猜哪个套餐是运营主推——后端没有这个字段。
 */
@Composable
internal fun PayPlanSection(state: PayUiState, onSelect: (Int) -> Unit) {
    Column(verticalArrangement = Arrangement.spacedBy(Spacing.sm)) {
        PaySectionTitle(text = SECTION_TITLE)
        if (state.plans.isEmpty()) {
            PlanEmptyHint()
            return@Column
        }
        val bestId = bestValuePlanId(state.plans)
        state.plans.chunked(PLANS_PER_ROW).forEach { rowPlans ->
            Row(horizontalArrangement = Arrangement.spacedBy(Spacing.sm)) {
                rowPlans.forEach { plan ->
                    PlanCard(
                        plan = plan,
                        selected = plan.id == state.selectedPlanId,
                        recommended = plan.id == bestId,
                        onClick = { onSelect(plan.id) },
                        modifier = Modifier.weight(1f),
                    )
                }
                repeat(PLANS_PER_ROW - rowPlans.size) {
                    Spacer(modifier = Modifier.weight(1f))
                }
            }
        }
    }
}

/** 日均价最低的那档当作「推荐」；天数非正的脏数据不参与比较。 */
private fun bestValuePlanId(plans: List<PayPlan>): Int? =
    plans.filter { it.period.days > 0 }
        .minByOrNull { it.priceYuan / it.period.days }
        ?.id

@Composable
private fun PlanEmptyHint() {
    Text(
        text = "暂无可购买的套餐，稍后再来看看",
        style = MaterialTheme.typography.bodySmall,
        color = starveilExtraColors.textMuted,
        modifier = Modifier
            .fillMaxWidth()
            .clip(AppShape.medium)
            .background(starveilExtraColors.chipBackground)
            .padding(horizontal = Spacing.md, vertical = Spacing.sm),
    )
}

@Composable
private fun PlanCard(
    plan: PayPlan,
    selected: Boolean,
    recommended: Boolean,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(
        modifier = modifier
            .clip(AppShape.large)
            .background(
                if (selected) {
                    MaterialTheme.colorScheme.primaryContainer
                } else {
                    starveilExtraColors.surfaceCard
                },
            )
            .border(
                width = if (selected) SELECTED_BORDER else Spacing.hairline,
                color = if (selected) {
                    MaterialTheme.colorScheme.primary
                } else {
                    starveilExtraColors.divider
                },
                shape = AppShape.large,
            )
            .clickable(onClick = onClick)
            .padding(horizontal = Spacing.sm, vertical = Spacing.md),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(Spacing.xs),
    ) {
        PlanBadge(selected = selected, recommended = recommended)
        Text(
            text = plan.period.title,
            style = MaterialTheme.typography.labelMedium,
            color = if (selected) {
                MaterialTheme.colorScheme.onSurface
            } else {
                starveilExtraColors.textMuted
            },
            maxLines = 1,
        )
        Row(
            verticalAlignment = Alignment.Bottom,
            horizontalArrangement = Arrangement.spacedBy(Spacing.xxs),
        ) {
            Text(
                text = CURRENCY,
                style = MaterialTheme.typography.labelMedium,
                color = planPriceColor(selected),
                modifier = Modifier.padding(bottom = CURRENCY_BASELINE),
            )
            Text(
                text = plan.priceText,
                style = MaterialTheme.typography.headlineSmall,
                fontWeight = FontWeight.Bold,
                color = planPriceColor(selected),
                maxLines = 1,
            )
        }
        Text(
            text = plan.dailyPrice,
            style = MaterialTheme.typography.labelSmall,
            color = starveilExtraColors.textFaint,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

/**
 * 卡片顶部的角标位：固定高度，保证三张卡的小标题在同一条水平线上。
 *
 * 已选 > 推荐 > 空。角标底色不用 `primary` 的容器色，而是实心主色块，
 * 在深色卡面上更抓眼。
 */
@Composable
private fun PlanBadge(selected: Boolean, recommended: Boolean) {
    Box(modifier = Modifier.fillMaxWidth(), contentAlignment = Alignment.Center) {
        when {
            selected -> BadgePill(text = BADGE_SELECTED, filled = true)
            recommended -> BadgePill(text = BADGE_RECOMMENDED, filled = false)
            else -> Spacer(modifier = Modifier.height(BADGE_HEIGHT))
        }
    }
}

@Composable
private fun BadgePill(text: String, filled: Boolean) {
    val accent = MaterialTheme.colorScheme.primary
    Text(
        text = text,
        style = MaterialTheme.typography.labelSmall,
        fontWeight = FontWeight.SemiBold,
        color = if (filled) MaterialTheme.colorScheme.onPrimary else accent,
        maxLines = 1,
        modifier = Modifier
            .clip(AppShape.full)
            .background(if (filled) accent else accent.copy(alpha = BADGE_BG_ALPHA))
            .padding(horizontal = Spacing.sm, vertical = Spacing.xxs),
    )
}

/** 价格色：选中跟主色，未选保持会员金（价格是这张卡的卖点）。 */
@Composable
private fun planPriceColor(selected: Boolean) =
    if (selected) MaterialTheme.colorScheme.primary else starveilExtraColors.brandGold

private const val SECTION_TITLE = "选择套餐"
private const val CURRENCY = "¥"
private const val BADGE_SELECTED = "已选"
private const val BADGE_RECOMMENDED = "推荐"
private const val PLANS_PER_ROW = 3
private const val BADGE_BG_ALPHA = 0.18f

/** 角标位高度：恰好容下一枚胶囊，让三张卡的小标题对齐。 */
private val BADGE_HEIGHT: Dp = Spacing.lg + Spacing.xxs

/** 选中描边用 2dp：1dp 在深色底上几乎看不出来。 */
private val SELECTED_BORDER: Dp = Spacing.xxs

/** ¥ 与金额底部对齐时抬 2dp，避免符号压住数字的基线。 */
private val CURRENCY_BASELINE: Dp = Spacing.xxs

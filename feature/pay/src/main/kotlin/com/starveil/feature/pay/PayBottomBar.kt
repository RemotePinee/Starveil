package com.starveil.feature.pay

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.AppShape
import com.starveil.core.designsystem.token.IconSize
import com.starveil.core.designsystem.token.Spacing
import com.starveil.core.model.PayPlan

/**
 * 底部固定提交栏：一行「合计 ¥29.9    [立即支付]」。
 *
 * 金额与标签同行、按钮压到 40dp、不再画顶部分割线：
 * 支付页底部是一条动作条，不是又一块内容区，高度越省，套餐与卡密能露出来的越多。
 * 单集模式扣的是积分，没有"合计"，按钮沿用 [PayUiState.submitLabel]。
 */
@Composable
internal fun PayBottomBar(
    state: PayUiState,
    onPay: () -> Unit,
) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .background(MaterialTheme.colorScheme.surface)
            .padding(horizontal = Spacing.pageHorizontal, vertical = Spacing.sm),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(Spacing.md),
    ) {
        if (state.isEpisodeMode) {
            Spacer(modifier = Modifier.weight(WEIGHT_FULL))
        } else {
            TotalInline(plan = state.selectedPlan, modifier = Modifier.weight(WEIGHT_FULL))
        }
        Button(
            onClick = onPay,
            enabled = state.canSubmit,
            modifier = Modifier.height(ACTION_HEIGHT),
            shape = AppShape.medium,
            contentPadding = PaddingValues(horizontal = Spacing.xl),
            colors = ButtonDefaults.buttonColors(
                containerColor = MaterialTheme.colorScheme.primary,
                contentColor = MaterialTheme.colorScheme.onPrimary,
                disabledContainerColor = starveilExtraColors.chipBackground,
                disabledContentColor = starveilExtraColors.textFaint,
            ),
        ) {
            when {
                state.isSubmitting -> CircularProgressIndicator(
                    modifier = Modifier.size(IconSize.sm),
                    color = MaterialTheme.colorScheme.onPrimary,
                    strokeWidth = Spacing.xxs,
                )

                state.isEpisodeMode -> Text(
                    text = state.submitLabel,
                    style = MaterialTheme.typography.labelLarge,
                )

                // 已是会员：这是续费，不是开通。文案必须跟着身份变
                else -> Text(
                    text = if (state.isMember) ACTION_RENEW else ACTION_PAY,
                    style = MaterialTheme.typography.labelLarge,
                )
            }
        }
    }
}

/** 合计与金额排在同一行：小标题弱化、金额用大一号的会员金，不再上下两行。 */
@Composable
private fun TotalInline(plan: PayPlan?, modifier: Modifier = Modifier) {
    Row(
        modifier = modifier,
        verticalAlignment = Alignment.Bottom,
        horizontalArrangement = Arrangement.spacedBy(Spacing.xs),
    ) {
        Text(
            text = TOTAL_LABEL,
            style = MaterialTheme.typography.labelSmall,
            color = starveilExtraColors.textFaint,
            modifier = Modifier.padding(bottom = CURRENCY_BASELINE),
        )
        if (plan == null) {
            Text(
                text = TOTAL_EMPTY,
                style = MaterialTheme.typography.bodySmall,
                color = starveilExtraColors.textMuted,
            )
            return@Row
        }
        Text(
            text = CURRENCY,
            style = MaterialTheme.typography.labelMedium,
            color = starveilExtraColors.brandGold,
            modifier = Modifier.padding(bottom = CURRENCY_BASELINE),
        )
        Text(
            text = plan.priceText,
            style = MaterialTheme.typography.titleLarge,
            fontWeight = FontWeight.Bold,
            color = starveilExtraColors.brandGold,
            maxLines = 1,
        )
    }
}

private const val TOTAL_LABEL = "合计"
private const val TOTAL_EMPTY = "未选择套餐"
private const val ACTION_PAY = "立即支付"
private const val ACTION_RENEW = "立即续费"
private const val CURRENCY = "¥"
private const val WEIGHT_FULL = 1f

/** 按钮高度 40dp：一行动作条里够拇指点，又不把整块支付区顶高。 */
private val ACTION_HEIGHT = Spacing.xxl + Spacing.sm

/** ¥ 与金额底部对齐时抬 2dp，避免符号压住数字的基线。 */
private val CURRENCY_BASELINE = Spacing.xxs

package com.starveil.feature.user

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.AppShape
import com.starveil.core.designsystem.token.Spacing
import com.starveil.core.model.PayPlan

/**
 * 「积分兑会员」区块与它的二次确认弹窗。
 *
 * 单独成文件而不是塞进 `PointsScreen`：那边已经贴着 400 行的闸门，而这块只依赖
 * [PayPlan] 的积分价，跟签到/任务没有任何交集，改价目表口径时不该动页面主体。
 *
 * 只画可兑换的档位（`pointsPrice > 0`），过滤在 ViewModel 里做完；
 * 空列表时整块不出现——留一个空壳标题会让用户以为加载失败。
 */

/** 可兑换档位列表：每行「套餐名 + 积分价 + 兑换按钮」。 */
@Composable
internal fun PointsRedeemSection(
    plans: List<PayPlan>,
    points: Int,
    redeeming: Boolean,
    onRedeem: (PayPlan) -> Unit,
) {
    Column(verticalArrangement = Arrangement.spacedBy(Spacing.md)) {
        SectionTitle(text = REDEEM_TITLE)
        plans.forEach { plan ->
            RedeemPlanRow(
                plan = plan,
                points = points,
                redeeming = redeeming,
                onClick = { onRedeem(plan) },
            )
        }
    }
}

/** 一行套餐。余额不够时按钮置灰并直接写「积分不足」，比点下去弹错误更省一次往返。 */
@Composable
private fun RedeemPlanRow(
    plan: PayPlan,
    points: Int,
    redeeming: Boolean,
    onClick: () -> Unit,
) {
    val enough = points >= plan.pointsPrice
    Surface(
        shape = AppShape.medium,
        color = starveilExtraColors.surfaceCard,
        modifier = Modifier.fillMaxWidth(),
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = Spacing.lg, vertical = Spacing.md),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Column(modifier = Modifier.weight(WEIGHT_FULL)) {
                // 套餐名用 period 的中文名：后端 title 是运营可改的自由文案，
                // 同一个 period 在不同站可能叫「月度会员」，列表要能横向比较
                Text(
                    text = plan.period.title,
                    style = MaterialTheme.typography.titleMedium,
                    color = MaterialTheme.colorScheme.onSurface,
                )
                Text(
                    text = rowCaption(plan),
                    style = MaterialTheme.typography.labelSmall,
                    color = starveilExtraColors.textFaint,
                )
            }
            TextButton(onClick = onClick, enabled = enough && !redeeming) {
                Text(text = if (enough) ACTION_REDEEM else ACTION_NOT_ENOUGH)
            }
        }
    }
}

/**
 * 二次确认弹窗。
 *
 * 兑换不可撤销（积分扣了不会退），哪怕只是积分不是钱，也要多一次确认；
 * 弹窗文案里带档位天数，用户不用回头核对刚才点的是哪一行。
 */
@Composable
internal fun RedeemConfirmDialog(
    plan: PayPlan,
    redeeming: Boolean,
    onConfirm: () -> Unit,
    onDismiss: () -> Unit,
) {
    AlertDialog(
        onDismissRequest = { if (!redeeming) onDismiss() },
        // 与分享确认弹窗同款：不叠 tonal 提亮，层级靠 containerColor 与窗外遮罩
        tonalElevation = Spacing.none,
        title = { Text(text = CONFIRM_TITLE) },
        text = { Text(text = confirmText(plan)) },
        confirmButton = {
            TextButton(onClick = onConfirm, enabled = !redeeming) {
                Text(text = if (redeeming) REDEEMING else ACTION_REDEEM)
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss, enabled = !redeeming) {
                Text(text = ACTION_CANCEL)
            }
        },
    )
}

/** 行副标题：「300 积分 · 30 天」。先给积分价，用户扫一眼就能和余额比对。 */
private fun rowCaption(plan: PayPlan): String =
    "${plan.pointsPrice} 积分 · ${plan.period.days} 天"

private fun confirmText(plan: PayPlan): String =
    "用 ${plan.pointsPrice} 积分兑换 ${plan.period.days} 天会员？"

private const val WEIGHT_FULL = 1f
private const val REDEEM_TITLE = "积分兑会员"
private const val CONFIRM_TITLE = "确认兑换"
private const val ACTION_REDEEM = "兑换"
private const val ACTION_NOT_ENOUGH = "积分不足"
private const val ACTION_CANCEL = "取消"
private const val REDEEMING = "兑换中…"

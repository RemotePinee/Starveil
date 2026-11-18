package com.starveil.feature.pay

import com.starveil.core.common.AppResult
import com.starveil.core.data.PayRepository
import com.starveil.core.model.PayOrderState
import com.starveil.core.model.PayOrderStatus
import com.starveil.core.model.PayPlan

/**
 * 订单收口：查单 → 判断是否已支付。
 *
 * 从 `PayViewModel` 里拆出来有两个原因：ViewModel 的类体行数上限（detekt LargeClass 200），
 * 以及这段流程是纯"接口 → 结果"的转换，不碰 UI 状态，单独测更容易。
 *
 * **权益由服务端在支付回调里发放**（`SettleOrder`：标记 paid + 按订单快照的天数加会员，
 * 同一个事务）。回跳这里只查单确认状态，绝不能再调 `v1.user/redeemPlan`——
 * 那个接口走的是积分兑换（扣 `member_plan.points_price` 的积分、按 `plan.days` 加会员），
 * 既不看订单号也不看是否已支付。历史上回跳调它，会让一次付款发两次权益：
 * 回调加一次，回跳再扣一次积分加一次时长。
 */
internal class PayOrderFlow(private val payRepository: PayRepository) {

    /** 下单：价格用页面手上选中的套餐展示价，不再为了一次下单重拉整份价目表。 */
    suspend fun place(plan: PayPlan, payment: String): AppResult<com.starveil.core.model.PayOrder> =
        payRepository.pay(plan.id, plan.priceText, payment)

    /**
     * 回跳结算：只查单，不发权益。
     *
     * 已支付时权益已经在服务端回调里发完，这里给一句"已开通"即可，重复查单是幂等的；
     * 退款/关闭/未支付三态只给可操作文案，不碰会员状态（[SettlementResult.activated] 为 false）。
     */
    suspend fun settle(orderCode: String): SettlementResult =
        when (val status = payRepository.orderStatus(orderCode)) {
            is AppResult.Failure -> SettlementResult.Failed(status.error.toPayMessage())
            is AppResult.Success -> settlePaid(status.value)
        }

    /**
     * 四态 -> 结算结果。
     *
     * 退款单必须明确说"已退款"：以前非 0 即已支付，退款单会落到"支付成功，会员已开通"，
     * 用户以为钱白花了。
     */
    private fun settlePaid(status: PayOrderStatus): SettlementResult = when (status.state) {
        PayOrderState.PAID -> SettlementResult.Settled(status, activated = true, message = PAID_MESSAGE)
        PayOrderState.REFUNDED -> SettlementResult.Settled(status, activated = false, message = REFUNDED_MESSAGE)
        PayOrderState.CLOSED -> SettlementResult.Settled(status, activated = false, message = CLOSED_MESSAGE)
        PayOrderState.UNPAID -> SettlementResult.Settled(status, activated = false, message = UNPAID_MESSAGE)
    }
}

/** 未支付提示。只清订单号不报错，这里给一句可操作提示。 */
private const val UNPAID_MESSAGE = "订单未支付，可重新选择套餐支付"

/** 已退款：钱已经退回，权益也得跟着收回，提示用户重新下单。 */
private const val REFUNDED_MESSAGE = "订单已退款，如需继续观看请重新购买"

/** 已关闭/失败：单子不再有效，重试同一单只会拿到同一状态。 */
private const val CLOSED_MESSAGE = "订单已关闭"

private const val PAID_MESSAGE = "支付成功，会员已开通"

/** 回跳结算结果。`Failed` 表示连订单状态都没拿到，调用方只提示不重试。 */
internal sealed interface SettlementResult {

    data class Settled(
        val status: PayOrderStatus,
        val activated: Boolean,
        val message: String,
    ) : SettlementResult

    data class Failed(val message: String) : SettlementResult
}

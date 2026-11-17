package com.starveil.feature.pay

import com.starveil.core.common.AppResult
import com.starveil.core.data.PayRepository
import com.starveil.core.model.PayOrderStatus
import com.starveil.core.model.PayPlan

/**
 * 订单收口：查单 → 判断是否已支付。
 *
 * 从 `PayViewModel` 里拆出来有两个原因：ViewModel 的类体行数上限（detekt LargeClass 200），
 * 以及这段流程是纯"接口 → 结果"的转换，不碰 UI 状态，单独测更容易。
 *
 * **权益由服务端在支付回调里发放**（`SettleOrder`：标记 paid + 按订单快照的天数加会员，
 * 同一个事务）。回跳这里只查单确认状态，绝不能再调 `v1.user/group`——
 * 那个接口走的是积分兑换（扣 `account_group.Price` 的积分、加 `Months` 个月），
 * 既不看订单号也不看是否已支付。历史上回跳调它，会让一次付款发两次权益：
 * 回调加一次，回跳再扣一次积分加一次时长。
 */
internal class PayOrderFlow(private val payRepository: PayRepository) {

    /** 下单：返回订单号与 H5 地址，由调用方决定怎么打开（:app 用系统浏览器）。 */
    suspend fun place(plan: PayPlan, payment: String): AppResult<com.starveil.core.model.PayOrder> =
        payRepository.pay(plan.id, payment)

    /**
     * 回跳结算：只查单，不发权益。
     *
     * `order_status == 0` 表示未支付（旧契约沿用）；已支付时权益已经在服务端回调里发完，
     * 这里给一句"已开通"即可，重复查单是幂等的。
     */
    suspend fun settle(orderCode: String): SettlementResult =
        when (val status = payRepository.orderStatus(orderCode)) {
            is AppResult.Failure -> SettlementResult.Failed(status.error.toPayMessage())
            is AppResult.Success -> settlePaid(status.value)
        }

    private fun settlePaid(status: PayOrderStatus): SettlementResult = when {
        !status.isPaid -> SettlementResult.Settled(status, activated = false, message = UNPAID_MESSAGE)
        else -> SettlementResult.Settled(status, activated = true, message = "支付成功，会员已开通")
    }
}

/** 未支付提示。只清订单号不报错，这里给一句可操作提示。 */
private const val UNPAID_MESSAGE = "订单未支付，可重新选择套餐支付"

/** 回跳结算结果。`Failed` 表示连订单状态都没拿到，调用方只提示不重试。 */
internal sealed interface SettlementResult {

    data class Settled(
        val status: PayOrderStatus,
        val activated: Boolean,
        val message: String,
    ) : SettlementResult

    data class Failed(val message: String) : SettlementResult
}

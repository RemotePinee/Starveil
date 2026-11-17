package com.starveil.core.network.mapper

import com.starveil.core.model.CardRedeem
import com.starveil.core.model.CardType
import com.starveil.core.model.PayOrder
import com.starveil.core.model.PayOrderStatus
import com.starveil.core.model.PayPeriod
import com.starveil.core.model.PayPlan
import com.starveil.core.network.dto.BuyCardResultDto
import com.starveil.core.network.dto.MemberGroupDto
import com.starveil.core.network.dto.OrderDto
import com.starveil.core.network.dto.OrderStatusDto

/**
 * 支付 DTO -> 领域模型。
 *
 * 价目表只认 `member_plan` 下发的套餐：真实 `plan_id` + 以元为单位的售价。
 * 更早的后端只有 `group_points_*` 四个积分字段，那套口径已经随服务端下线，
 * 这里不再回退——`plans` 为空就是「后台未配置套餐」，页面走空态。
 *
 * 为什么不能拿数组下标兜底：后台下架一档后整体前移，用户看到的会是另一个套餐，
 * 而客户端还以为自己买的是屏幕上那一档。
 */

/** `period` 字符串 → 枚举；未知值返回 null，由调用方过滤。 */
private fun periodOf(raw: String): PayPeriod? = when (raw.lowercase()) {
    "day" -> PayPeriod.DAY
    "week" -> PayPeriod.WEEK
    "month" -> PayPeriod.MONTH
    "year" -> PayPeriod.YEAR
    else -> null
}

fun MemberGroupDto.toPlans(): List<PayPlan> = plans.mapNotNull { plan ->
    val period = periodOf(plan.period) ?: return@mapNotNull null
    val yuan = plan.priceYuan
    if (yuan <= 0.0) return@mapNotNull null
    // 真实 plan_id：下架一档不会让其它档位的 id 前移
    PayPlan(
        id = plan.planId,
        groupId = groupId,
        period = period,
        priceYuan = yuan,
        pointsPrice = plan.pointsPrice,
    )
}

fun OrderDto.toDomain(payUrl: String): PayOrder = PayOrder(
    orderCode = orderCode,
    priceYuan = orderPrice,
    payUrl = payUrl,
)

/**
 * 订单查询响应 -> 领域模型。只搬有数据来源的字段，不做换算：
 * `order_price` 是字符串（"10.00"）、时间是秒级时间戳。
 *
 * 状态码 -> 四态的解析不在这里做，[com.starveil.core.model.PayOrderStatus.state]
 * 统一收口，避免"哪个码算已支付"散落在映射层和页面层两处。
 */
fun OrderStatusDto.toDomain(): PayOrderStatus = PayOrderStatus(
    orderStatus = orderStatus,
    orderCode = orderCode,
    priceYuan = orderPrice,
    orderTime = orderTime,
    payType = orderPayType,
)

/**
 * 卡密核销结果 -> 领域模型。
 *
 * `card_type` 是自由字符串，"未知值"必须能安全落到 null（后端数据被改过时页面
 * 仍要能给出"兑换成功"的兜底提示），所以类型判定收在 [CardType.fromCode] 里。
 */
fun BuyCardResultDto.toDomain(): CardRedeem = CardRedeem(
    cardType = CardType.fromCode(cardType),
    cardValue = cardValue,
    groupId = groupId,
    membershipEnd = membershipEnd,
)

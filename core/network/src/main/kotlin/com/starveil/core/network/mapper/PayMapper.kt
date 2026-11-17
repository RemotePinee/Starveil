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
 * 两套价格口径，优先级从高到低：
 *   1. `plans`（member_plan 表）：带真实套餐 id 与「分」为单位的售价，新后端走这条；
 *   2. `group_points_day/week/month/year`：旧口径，积分 ÷10 当元，不足 10 分不出档位。
 *
 * 为什么不混用：旧口径的档位 id 是数组下标 +1，后台下架一档后整体前移，
 * 用户看到的会是另一个套餐；新口径用真实 plan_id，不会错位。
 */

/** `period` 字符串 → 枚举；未知值返回 null，由调用方过滤。 */
private fun periodOf(raw: String): PayPeriod? = when (raw.lowercase()) {
    "day" -> PayPeriod.DAY
    "week" -> PayPeriod.WEEK
    "month" -> PayPeriod.MONTH
    "year" -> PayPeriod.YEAR
    else -> null
}

fun MemberGroupDto.toPlans(): List<PayPlan> {
    if (plans.isNotEmpty()) {
        return plans.mapNotNull { plan ->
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
    }

    /*
     * 老后端：只有四个 points 字段，退回本地顺序号。
     *
     * id 一律给 0：新服务端下单只认 member_plan.id，顺序号 1..4 与真实套餐没有任何
     * 对应关系，拿它下单会买到（或买不到）完全不相干的一档。0 是"没有真实套餐"的
     * 显式标记，[DefaultPayRepository.pay] 会在发请求前就拒掉，UI 走"套餐信息不完整"。
     */
    val tiers = listOf(
        PayPeriod.DAY to pointsDay,
        PayPeriod.WEEK to pointsWeek,
        PayPeriod.MONTH to pointsMonth,
        PayPeriod.YEAR to pointsYear,
    )
    return tiers.mapNotNull { (period, points) ->
        val yuan = points / POINTS_PER_YUAN
        if (yuan <= 0) null
        else PayPlan(
            id = 0,
            groupId = groupId,
            period = period,
            priceYuan = yuan.toDouble(),
            points = points,
            // 老口径只有现金价：没有 member_plan 行就没有积分价，显式给 0 表示"不支持兑换"
            pointsPrice = 0,
        )
    }
}

fun OrderDto.toDomain(payUrl: String): PayOrder = PayOrder(
    orderCode = orderCode,
    priceYuan = orderPrice,
    points = orderPoints,
    payUrl = payUrl,
)

/**
 * 订单查询响应 -> 领域模型。字段一对一搬运，不做换算：
 * `order_price` 是字符串（"10.00"）、时间是秒级时间戳。
 *
 * 未支付判定不在这里做，[com.starveil.core.model.PayOrderStatus.isPaid] 统一收口，
 * 避免"0 是未支付"这个后端约定散落在映射层和页面层两处。
 */
fun OrderStatusDto.toDomain(): PayOrderStatus = PayOrderStatus(
    orderId = orderId,
    userId = userId,
    orderStatus = orderStatus,
    orderCode = orderCode,
    priceYuan = orderPrice,
    orderTime = orderTime,
    points = orderPoints,
    payType = orderPayType,
    payTime = orderPayTime,
    remarks = orderRemarks,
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

/** 按 10 积分 = 1 元折算。 */
private const val POINTS_PER_YUAN = 10

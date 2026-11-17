package com.starveil.core.model

/**
 * 支付领域模型（会员套餐 / 在线充值 / 卡密 / 单集购买）。
 *
 * 字段口径写在各自 KDoc 里，
 * 后端真实字段名与映射在 `:core:network` 的 `PayDto.kt` / `PayMapper.kt`。
 */

/**
 * 会员时长档位。
 *
 * `code` 是旧 `v1.user/group` 的 `long` 字段值；
 * `days` 只用于折算"低至 x 元/天"，年卡按 360 天算而不是 365
 */
enum class PayPeriod(val code: String, val title: String, val days: Int) {
    DAY("day", "日卡", 1),
    WEEK("week", "周卡", 7),
    MONTH("month", "月卡", 30),
    YEAR("year", "年卡", 360),
}

/**
 * 会员套餐。只有一套口径：后端 `member_plan` 表下发的真实套餐。
 *   - [id]      真实套餐 id（`plan_id`）。下单要用它——后台下架某一档后
 *               数组下标会整体前移，拿下标当 id 会充到另一个套餐上。
 *   - [priceYuan] 元，后端 `price_yuan` 原样（支持 29.9 这种小数）。
 *   - [pointsPrice] 积分价，0 表示该套餐不支持积分兑换（见 [redeemable]）。
 *
 * 更早的 `group_points_*` 积分档位已经随服务端一起下线，客户端不再保留
 * 「原始积分值」这类没有数据来源的字段。
 */
data class PayPlan(
    val id: Int,
    val groupId: Int,
    val period: PayPeriod,
    /** 元，可能是小数（29.9）。 */
    val priceYuan: Double,
    /**
     * 积分价（`points_price`）。0 = 不支持积分兑换——这是服务端的显式约定，
     * 不是「0 积分即可换」，所以判定只能写 `> 0`。
     */
    val pointsPrice: Int = 0,
) {
    /** 能否用积分兑换。未配积分价的套餐一律 false，UI 整块不出入口。 */
    val redeemable: Boolean get() = pointsPrice > 0

    /** 低至 x 元/天，两位小数；用 DecimalFormat("0.00")。 */
    val dailyPrice: String get() = "低至 %.2f 元/天".format(priceYuan / period.days)

    /** 展示用金额：整数省略小数位（30 显示 "30"，29.9 显示 "29.9"）。 */
    val priceText: String
        get() = if (priceYuan == priceYuan.toLong().toDouble()) priceYuan.toLong().toString() else priceYuan.toString()
}

/**
 * 下单结果。
 *
 * 后端只返回订单号，**不返回支付地址**：自己拼
 * `v1.user/pay?payment={渠道}&order_code={订单号}` 交给 WebView
 * [payUrl] 就是拼好的 H5 地址，
 * 由页面回调上抛给 `:app` 打开，本模块不启动浏览器。
 */
data class PayOrder(
    val orderCode: String,
    /** 后端 `order_price` 是字符串（"10.00"），原样保留，不做本地格式化。 */
    val priceYuan: String,
    val payUrl: String,
)

/**
 * 订单状态四态，对应后端 `order_status`：
 * 0 待支付 / 1 已支付 / 2 已退款 / 3 已关闭或失败。
 *
 * 以前是"0 未支付、其它即已支付"的两态判定，退款单会被当成支付成功：
 * 用户看到"会员已开通"，实际上钱已经退回去了。认不出的码按 [UNPAID] 处理——
 * 宁可让用户重试一次，也不能把没付的单当成已付。
 */
enum class PayOrderState {
    UNPAID,
    PAID,
    REFUNDED,
    CLOSED,
    ;

    companion object {
        /** 后端 `order_status` -> 状态；未知码落到 [UNPAID]。 */
        fun of(code: Int): PayOrderState = when (code) {
            PAID_CODE -> PAID
            REFUNDED_CODE -> REFUNDED
            CLOSED_CODE -> CLOSED
            else -> UNPAID
        }

        const val PAID_CODE = 1
        const val REFUNDED_CODE = 2
        const val CLOSED_CODE = 3
    }
}

/**
 * 订单状态（`GET v1.user/order?order_code=`）。
 *
 * 只保留有数据来源的字段：`order_id` / `user_id` / `order_points` /
 * `order_pay_time` / `order_remarks` 后端已经丢弃，不再搬到模型里——
 * 留着只会让人以为还有老后端在供数。
 *
 * [orderStatus] 是后端原始码，语义解析收在 [state]；页面不要再拿数字直接比较。
 * [priceYuan] 与 [payType] 后端都是字符串，保持原样（"10.00"、""）。
 */
data class PayOrderStatus(
    /** 后端原始 `order_status`，0 = 未支付。 */
    val orderStatus: Int,
    val orderCode: String,
    val priceYuan: String,
    /** 下单时间，秒级时间戳；0 表示后端没给。 */
    val orderTime: Long,
    /** 支付渠道码，未支付时为空串。 */
    val payType: String,
) {
    /** 四态判定。 */
    val state: PayOrderState get() = PayOrderState.of(orderStatus)

    /** 便捷属性：只有"已支付"才算付了钱。退款、关闭都不算。 */
    val isPaid: Boolean get() = state == PayOrderState.PAID

    /** 页面展示用文案。 */
    val statusText: String
        get() = when (state) {
            PayOrderState.UNPAID -> "待支付"
            PayOrderState.PAID -> "已支付"
            PayOrderState.REFUNDED -> "已退款"
            PayOrderState.CLOSED -> "已关闭"
        }
}

/**
 * 充值提示，合并了的两个接口：
 * - `v1.user/payTip`：`data.url` 是在线充值外部页面，
 * 提示文案在响应壳的 `msg` 上，不在 `data` 里；
 * - `v1.user/goldTip`：`msg` 是最低提现额、
 * `info` 是提现比例说明，与支付页无关，留在模型里给金币页复用。
 */
data class PayTips(
    val payHint: String,
    val payUrl: String,
    val goldHint: String,
    val goldInfo: String,
) {
    /** 只在 url 非空时显示在线充值入口。 */
    val hasExternalRecharge: Boolean get() = payUrl.isNotBlank()
}

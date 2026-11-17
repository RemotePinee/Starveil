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
 * 会员套餐。
 *
 * 有两套口径，新客户端优先用后端下发的真实套餐（member_plan 表）：
 *   - [id]      真实套餐 id（`plan_id`）。下单要用它——后台下架某一档后
 *               四档数组的下标会整体前移，拿下标当 id 会充到另一个套餐上。
 *               老后端没有 `plans` 时退回本地顺序号（1..4），此时仅用于选中态。
 *   - [priceYuan] 元。新口径 = `price_cents / 100` 四舍五入；旧口径 = `group_points_* / 10`。
 *   - [points]  旧口径的原始积分值，新口径为 0，只用于「需 X 积分」这类文案。
 *   - [pointsPrice] 积分价，0 表示该套餐不支持积分兑换（见 [redeemable]）。
 */
data class PayPlan(
    val id: Int,
    val groupId: Int,
    val period: PayPeriod,
    /** 元，可能是小数（29.9）。新口径直接用后端 `price_yuan`，旧口径是 `group_points_* / 10`。 */
    val priceYuan: Double,
    /** 后端原始积分值（旧口径），新口径为 0。 */
    val points: Int = 0,
    /**
     * 积分价（`points_price`）。0 = 不支持积分兑换——这是服务端的显式约定，
     * 不是「0 积分即可换」，所以判定只能写 `> 0`。
     */
    val pointsPrice: Int = 0,
) {
    /** 能否用积分兑换。老后端 / 未配积分价的套餐一律 false，UI 整块不出入口。 */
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
    val points: Int,
    val payUrl: String,
)

/**
 * 订单状态（`GET v1.user/order?order_code=`）。
 *
 * 后端语义只有两种：`order_status == 0` 未支付，其它值即已支付——写的是
 * `if (data.order_status == 0) "未支付" else "支付成功"`，没有第三个分支，
 * 所以 [isPaid] 也不枚举其它状态，避免凭空造值。
 *
 * 字段名按后端 bean 逐条搬运，[priceYuan] 与 [payType] 后端都是字符串，
 * 保持原样（"10.00"、""），不在模型层格式化或转数值。
 */
data class PayOrderStatus(
    val orderId: Int,
    val userId: Int,
    /** 后端原始 `order_status`，0 = 未支付。 */
    val orderStatus: Int,
    val orderCode: String,
    val priceYuan: String,
    /** 下单时间，秒级时间戳；0 表示后端没给。 */
    val orderTime: Long,
    /** 本单增加的积分（`order_points`）。 */
    val points: Int,
    /** 支付渠道码，未支付时为空串。 */
    val payType: String,
    /** 支付时间，秒级时间戳；0 表示未支付。 */
    val payTime: Long,
    val remarks: String,
) {
    /** 旧判定：非 0 即已支付。 */
    val isPaid: Boolean get() = orderStatus != UNPAID_ORDER_STATUS

    /** 页面展示用文案，与旧页的"未支付"/"支付成功"两句对齐。 */
    val statusText: String get() = if (isPaid) "已支付" else "待支付"

    companion object {
        /** 后端未支付状态码，唯一硬编码的那个 0。 */
        const val UNPAID_ORDER_STATUS = 0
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

package com.starveil.core.data

import com.starveil.core.common.AppError
import com.starveil.core.common.AppResult
import com.starveil.core.model.PayOrderState
import com.starveil.core.model.PayPlan
import com.starveil.core.model.CardType
import com.starveil.core.network.dto.ApiEnvelopeDto
import com.starveil.core.network.dto.BuyCardResultDto
import com.starveil.core.network.dto.GroupUpgradeDto
import com.starveil.core.network.dto.MemberGroupCatalogDto
import com.starveil.core.network.dto.MemberPlanDto
import com.starveil.core.network.dto.MemberGroupDto
import com.starveil.core.network.dto.OrderDto
import com.starveil.core.network.dto.OrderStatusDto
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.ResponseBody.Companion.toResponseBody
import retrofit2.HttpException
import retrofit2.Response
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.IOException

/**
 * 支付仓库：成功 / 业务失败 / 网络失败 / 空数据四条主路径，外加下单拼 H5 地址。
 *
 * 价目表只认 `member_plan` 行；只有 `group_points_*` 的响应必须落成空列表，
 * 而不是被客户端折算成"看起来能买"的档位。
 */
class DefaultPayRepositoryTest {

    @Test
    fun `plans maps member plan rows and keeps the real plan ids`() = runTest {
        val repository = DefaultPayRepository(FakePayApi(groups = { success(planCatalog()) }), TEST_HOST)

        val plans = (repository.plans() as AppResult.Success).value

        // 真实 plan_id 必须原样带出来：下单靠它，不能拿数组下标当 id
        assertEquals(listOf(3, 4), plans.map { it.id })
        assertEquals(listOf(30.0, 360.0), plans.map { it.priceYuan })
        assertTrue(plans.all { it.groupId == 3 })
    }

    @Test
    fun `plans is empty when the group only has the retired points fields`() = runTest {
        // group_points_* 是已随服务端下线的老口径：客户端不再回退造 id=0 的档位，
        // 空数组的语义就是「后台未配置套餐」，页面走空态
        val repository = DefaultPayRepository(FakePayApi(groups = { success(groupCatalog()) }), TEST_HOST)

        assertEquals(emptyList<PayPlan>(), (repository.plans() as AppResult.Success).value)
    }

    @Test
    fun `plans keeps backend business message on failure`() = runTest {
        val repository = DefaultPayRepository(
            FakePayApi(groups = { ApiEnvelopeDto(code = 403, msg = "请先登录") }),
            TEST_HOST,
        )

        val error = (repository.plans() as AppResult.Failure).error

        assertTrue(error is AppError.Business)
        assertEquals("请先登录", (error as AppError.Business).message)
    }

    @Test
    fun `plans turns io exception into network error`() = runTest {
        val repository = DefaultPayRepository(
            FakePayApi(groups = { throw IOException("offline") }),
            TEST_HOST,
        )

        assertTrue((repository.plans() as AppResult.Failure).error is AppError.Network)
    }

    @Test
    fun `plans returns empty list when catalog has no paid group`() = runTest {
        val empty = ApiEnvelopeDto(code = 200, msg = "success", data = MemberGroupCatalogDto())
        val repository = DefaultPayRepository(FakePayApi(groups = { empty }), TEST_HOST)

        val plans = (repository.plans() as AppResult.Success).value

        assertEquals(emptyList<PayPlan>(), plans)
    }

    @Test
    fun `pay orders the plan price and builds the h5 payment url`() = runTest {
        val order = OrderDto(orderCode = "PAY1", orderPrice = "30", orderPoints = 300)
        // 不提供 groups：下单路径只要还拉一次价目表，这里就直接失败
        val api = FakePayApi(
            order = { ApiEnvelopeDto(code = 200, msg = "下单成功", data = order) },
        )

        val result = DefaultPayRepository(api, TEST_HOST)
            .pay(planId = 3, priceText = "30", paymentCode = "alipay")

        val payOrder = (result as AppResult.Success).value
        assertEquals("30", api.lastPrice)
        // 支付通道必须随建单上报：只拿去拼支付页地址等于没传给服务端
        assertEquals("alipay", api.lastPayment)
        assertEquals("PAY1", payOrder.orderCode)
        assertEquals(
            "$TEST_HOST/api/v1.user/pay?payment=alipay&order_code=PAY1",
            payOrder.payUrl,
        )
    }

    @Test
    fun `pay does not refetch the price table`() = runTest {
        val api = FakePayApi(
            order = { ApiEnvelopeDto(code = 200, msg = "下单成功", data = OrderDto(orderCode = "PAY3")) },
        )

        val result = DefaultPayRepository(api, TEST_HOST)
            .pay(planId = 3, priceText = "30", paymentCode = "alipay")

        // 页面已经拿着选中的套餐价：多一次价目表往返只会在它抖动时让用户下不了单
        assertTrue(result is AppResult.Success)
        assertEquals(0, api.groupCalls)
    }

    @Test
    fun `pay sends the plan id, not the amount, as the order key`() = runTest {
        val api = FakePayApi(
            order = { ApiEnvelopeDto(code = 200, msg = "下单成功", data = OrderDto(orderCode = "PAY2")) },
        )

        DefaultPayRepository(api, TEST_HOST).pay(planId = 4, priceText = "360", paymentCode = "wxpay")

        // 年卡：套餐 id 4、展示价 360。带上去的必须是 id，金额只供服务端比对是否过期
        assertEquals(4, api.lastPlanId)
        assertEquals("360", api.lastPrice)
        assertEquals("wxpay", api.lastPayment)
    }

    @Test
    fun `pay turns 409 into a price-changed error instead of a generic http error`() = runTest {
        // 错误体不是响应壳：apiCall 只能落到 AppError.Http(409)
        val plain = FakePayApi(
            order = { throw HttpException(Response.error<Any>(409, PRICE_MISMATCH_HTTP_BODY)) },
        )
        val plainError =
            (DefaultPayRepository(plain, TEST_HOST).pay(3, "30", "alipay") as AppResult.Failure).error

        // 错误体是 {code,msg} 壳时 apiCall 先折成 Business(409)；两种落法文案必须一致
        val enveloped = FakePayApi(
            order = { throw HttpException(Response.error<Any>(409, PRICE_MISMATCH_ENVELOPE_BODY)) },
        )
        val envelopedError =
            (DefaultPayRepository(enveloped, TEST_HOST).pay(3, "30", "alipay") as AppResult.Failure).error

        assertTrue(plainError is AppError.Business)
        assertEquals(409, (plainError as AppError.Business).code)
        assertEquals("价格已变化，请刷新后重试", plainError.message)
        assertEquals("价格已变化，请刷新后重试", (envelopedError as AppError.Business).message)
    }

    @Test
    fun `order status maps the paid order returned by the backend`() = runTest {
        val api = FakePayApi(
            status = {
                ApiEnvelopeDto(
                    code = 200,
                    msg = "success",
                    data = OrderStatusDto(
                        orderId = 12,
                        userId = 64,
                        orderStatus = 1,
                        orderCode = "PAY1",
                        orderPrice = "30.00",
                        orderTime = 1574183766,
                        orderPoints = 300,
                        orderPayType = "alipay",
                        orderPayTime = 1574183899,
                    ),
                )
            },
        )

        val status = (DefaultPayRepository(api, TEST_HOST).orderStatus("PAY1") as AppResult.Success).value

        assertEquals("PAY1", api.lastOrderCode)
        assertEquals(PayOrderState.PAID, status.state)
        assertTrue(status.isPaid)
        assertEquals("30.00", status.priceYuan)
    }

    @Test
    fun `order status keeps business message when the envelope fails`() = runTest {
        val api = FakePayApi(status = { ApiEnvelopeDto(code = 404, msg = "订单不存在") })

        val error = (DefaultPayRepository(api, TEST_HOST).orderStatus("PAY1") as AppResult.Failure).error

        assertTrue(error is AppError.Business)
        assertEquals("订单不存在", (error as AppError.Business).message)
    }

    @Test
    fun `redeem plan posts the plan id of a redeemable plan`() = runTest {
        val api = FakePayApi(
            groups = { success(planCatalog()) },
            redeem = { ApiEnvelopeDto(code = 200, msg = "兑换成功") },
        )
        val repository = DefaultPayRepository(api, TEST_HOST)
        // 顺带验证 points_price 透传：只有带积分价的套餐才出现在兑换入口里
        val plan = requireNotNull(
            (repository.plans() as AppResult.Success).value.firstOrNull { it.redeemable },
        )

        val result = repository.redeemPlan(plan.id)

        assertTrue(result is AppResult.Success)
        // 只发 plan_id：天数、积分价都由服务端按套餐定
        assertEquals(3, api.lastRedeemPlanId)
        assertEquals(300, plan.pointsPrice)
    }

    @Test
    fun `redeem plan keeps the backend message when points are not enough`() = runTest {
        val api = FakePayApi(redeem = { ApiEnvelopeDto(code = 400, msg = "积分不足，无法兑换该套餐") })

        val error = (DefaultPayRepository(api, TEST_HOST).redeemPlan(3) as AppResult.Failure).error

        assertTrue(error is AppError.Business)
        assertEquals(400, (error as AppError.Business).code)
        // 服务端那句话原样透出：本地改写会把"积分不足"说成"操作失败"，用户不知道该去攒积分
        assertEquals("积分不足，无法兑换该套餐", error.message)
    }

    @Test
    fun `redeem card returns the card type and value of a redeemed card`() = runTest {
        val api = FakePayApi(
            buy = {
                ApiEnvelopeDto(
                    code = 200,
                    msg = "兑换成功",
                    data = BuyCardResultDto(
                        msg = "兑换成功",
                        cardType = "vip",
                        cardValue = 30,
                        groupId = 3,
                        membershipEnd = 1_799_999_999,
                    ),
                )
            },
        )

        val result = DefaultPayRepository(api, TEST_HOST).redeemCard("CARD-123456", "PWD-1")

        val redeem = (result as AppResult.Success).value
        // 卡号原样上报：trim + 大写是页面层的事，仓库不做第二遍规范化
        assertEquals("CARD-123456", api.lastCardNo)
        assertEquals("PWD-1", api.lastCardPwd)
        // 会员卡面值是"天数"，页面据此提示"会员延长 30 天"，不再写死"会员已到账"
        assertEquals(CardType.VIP, redeem.cardType)
        assertEquals(30, redeem.cardValue)
        assertEquals(1_799_999_999L, redeem.membershipEnd)
    }

    @Test
    fun `redeem card keeps the backend message when the card is rejected`() = runTest {
        val api = FakePayApi(buy = { ApiEnvelopeDto(code = 409, msg = "卡密已被使用") })

        val result = DefaultPayRepository(api, TEST_HOST).redeemCard("CARD-1", "PWD-1")

        val error = (result as AppResult.Failure).error
        assertTrue(error is AppError.Business)
        // 409 的文案原样透出：具体是哪一种失败只有服务端知道，本地改写会把用户带偏
        assertEquals("卡密已被使用", (error as AppError.Business).message)
    }
}

/** 只实现本类用到的两个接口，其余方法由 [StubStarveilApi] 兜底抛异常。 */
internal class FakePayApi(
    private val groups: () -> ApiEnvelopeDto<MemberGroupCatalogDto> = { unusedPayApi() },
    private val order: () -> ApiEnvelopeDto<OrderDto> = { unusedPayApi() },
    private val status: () -> ApiEnvelopeDto<OrderStatusDto> = { unusedPayApi() },
    private val redeem: () -> ApiEnvelopeDto<GroupUpgradeDto> = { unusedPayApi() },
    private val buy: () -> ApiEnvelopeDto<BuyCardResultDto> = { unusedPayApi() },
) : StubStarveilApi() {

    var lastPlanId: Int? = null
    var lastPrice: String? = null
    var lastPayment: String? = null
    var lastOrderCode: String? = null
    var lastRedeemPlanId: Int? = null
    /** 最近一次卡密兑换上报的卡号与密码：仓库不规范化，页面传来的原样透传。 */
    var lastCardNo: String? = null
    var lastCardPwd: String? = null
    var groupCalls: Int = 0
        private set

    override suspend fun memberGroups(): ApiEnvelopeDto<MemberGroupCatalogDto> {
        groupCalls += 1
        return groups()
    }

    override suspend fun createOrder(
        planId: Int,
        payment: String,
        price: String,
    ): ApiEnvelopeDto<OrderDto> {
        lastPlanId = planId
        lastPrice = price
        lastPayment = payment
        return order()
    }

    override suspend fun orderStatus(orderCode: String): ApiEnvelopeDto<OrderStatusDto> {
        lastOrderCode = orderCode
        return status()
    }

    override suspend fun redeemPlan(planId: Int): ApiEnvelopeDto<GroupUpgradeDto> {
        lastRedeemPlanId = planId
        return redeem()
    }

    override suspend fun buyCard(cardNo: String, cardPwd: String): ApiEnvelopeDto<BuyCardResultDto> {
        lastCardNo = cardNo
        lastCardPwd = cardPwd
        return buy()
    }
}

internal fun success(catalog: MemberGroupCatalogDto) =
    ApiEnvelopeDto(code = 200, msg = "success", data = catalog)

/** 只有老口径 group_points_* 的价目表：没有 member_plan 行，客户端不再据此造档位。 */
internal fun groupCatalog() = MemberGroupCatalogDto(
    list = mapOf(
        "3" to MemberGroupDto(
            groupId = 3,
            groupName = "VIP会员",
            groupStatus = 1,
            pointsDay = 9,
            pointsWeek = 70,
            pointsMonth = 300,
            pointsYear = 3600,
        ),
    ),
)

/**
 * 带 `member_plan` 真实套餐 id 的价目表，映射与下单用例都用它。
 *
 * 月卡 id=3 价 30、年卡 id=4 价 360，与上面 groupCatalog 的积分档位一一对应，
 * 便于对照"同一份后台配置在新旧口径下的差别"。
 */
internal fun planCatalog() = MemberGroupCatalogDto(
    list = mapOf(
        "3" to MemberGroupDto(
            groupId = 3,
            groupName = "VIP会员",
            groupStatus = 1,
            plans = listOf(
                MemberPlanDto(planId = 3, period = "month", days = 30, priceYuan = 30.0, pointsPrice = 300),
                MemberPlanDto(planId = 4, period = "year", days = 365, priceYuan = 360.0, pointsPrice = 3600),
            ),
        ),
    ),
)

/** 站点根地址只用于拼 H5 地址，测试里用保留域名，不指向真实站点。 */
internal const val TEST_HOST = "https://starveil.test"

private fun unusedPayApi(): Nothing = throw UnsupportedOperationException("not used in this test")

private val JSON = "application/json".toMediaType()

/** 不是响应壳的 409 错误体：`apiCall` 只能折成 `AppError.Http`。 */
private val PRICE_MISMATCH_HTTP_BODY = "pricing mismatch".toResponseBody(JSON)

/** 响应壳形式的 409 错误体：`apiCall` 会先折成 `AppError.Business`。 */
private val PRICE_MISMATCH_ENVELOPE_BODY =
    """{"code":409,"msg":"价格已变"}""".toResponseBody(JSON)

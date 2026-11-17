package com.starveil.core.data

import com.starveil.core.common.AppError
import com.starveil.core.common.AppResult
import com.starveil.core.model.PayPeriod
import com.starveil.core.model.PayPlan
import com.starveil.core.network.dto.ApiEnvelopeDto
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
 * 价格折算是的整数除法，所以夹具里日卡 9 积分
 * 折不出元，必须被过滤掉而不是变成 ¥0 套餐。
 */
class DefaultPayRepositoryTest {

    @Test
    fun `plans maps paid group tiers and drops zero price tiers`() = runTest {
        val repository = DefaultPayRepository(FakePayApi(groups = { success(groupCatalog()) }), TEST_HOST)

        val plans = (repository.plans() as AppResult.Success).value

        // 回退分支（老后端只有 points 字段）不再产出可下单的 planId，一律 0；
        // 价格映射仍要正确，否则价目表会显示错档
        assertEquals(listOf(0, 0, 0), plans.map { it.id })
        assertEquals(listOf(7.0, 30.0, 360.0), plans.map { it.priceYuan })
        assertTrue(plans.all { it.groupId == 3 })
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
        val api = FakePayApi(
            groups = { success(planCatalog()) },
            order = { ApiEnvelopeDto(code = 200, msg = "下单成功", data = order) },
        )

        val result = DefaultPayRepository(api, TEST_HOST).pay(planId = 3, paymentCode = "alipay")

        val payOrder = (result as AppResult.Success).value
        assertEquals("30", api.lastPrice)
        // 支付通道必须随建单上报：只拿去拼支付页地址等于没传给服务端
        assertEquals("alipay", api.lastPayment)
        assertEquals("PAY1", payOrder.orderCode)
        assertEquals(
            "$TEST_HOST/icciu_api.php/v1.user/pay?payment=alipay&order_code=PAY1",
            payOrder.payUrl,
        )
    }

    @Test
    fun `pay sends the plan id, not the amount, as the order key`() = runTest {
        val api = FakePayApi(
            groups = { success(planCatalog()) },
            order = { ApiEnvelopeDto(code = 200, msg = "下单成功", data = OrderDto(orderCode = "PAY2")) },
        )

        DefaultPayRepository(api, TEST_HOST).pay(planId = 4, paymentCode = "wxpay")

        // 年卡：套餐 id 4、展示价 360。带上去的必须是 id，金额只供服务端比对是否过期
        assertEquals(4, api.lastPlanId)
        assertEquals("360", api.lastPrice)
        assertEquals("wxpay", api.lastPayment)
    }

    @Test
    fun `pay turns 409 into a price-changed error instead of a generic http error`() = runTest {
        // 错误体不是响应壳：apiCall 只能落到 AppError.Http(409)
        val plain = FakePayApi(
            groups = { success(planCatalog()) },
            order = { throw HttpException(Response.error<Any>(409, PRICE_MISMATCH_HTTP_BODY)) },
        )
        val plainError = (DefaultPayRepository(plain, TEST_HOST).pay(3, "alipay") as AppResult.Failure).error

        // 错误体是 {code,msg} 壳时 apiCall 先折成 Business(409)；两种落法文案必须一致
        val enveloped = FakePayApi(
            groups = { success(planCatalog()) },
            order = { throw HttpException(Response.error<Any>(409, PRICE_MISMATCH_ENVELOPE_BODY)) },
        )
        val envelopedError =
            (DefaultPayRepository(enveloped, TEST_HOST).pay(3, "alipay") as AppResult.Failure).error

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
        assertTrue(status.isPaid)
        assertEquals("30.00", status.priceYuan)
        assertEquals(300, status.points)
        assertEquals(1574183899L, status.payTime)
    }

    @Test
    fun `order status keeps business message when the envelope fails`() = runTest {
        val api = FakePayApi(status = { ApiEnvelopeDto(code = 404, msg = "订单不存在") })

        val error = (DefaultPayRepository(api, TEST_HOST).orderStatus("PAY1") as AppResult.Failure).error

        assertTrue(error is AppError.Business)
        assertEquals("订单不存在", (error as AppError.Business).message)
    }

    @Test
    fun `upgrade membership posts the period code and group id`() = runTest {
        val api = FakePayApi(upgrade = { ApiEnvelopeDto(code = 200, msg = "success") })

        val result = DefaultPayRepository(api, TEST_HOST).upgradeMembership(3, PayPeriod.MONTH)

        assertTrue(result is AppResult.Success)
        // 旧接口字段 long = 时长档位串，group_id = 会员组
        assertEquals("month", api.lastPeriodCode)
        assertEquals("3", api.lastGroupId)
    }

    @Test
    fun `upgrade membership turns io exception into network error`() = runTest {
        val api = FakePayApi(upgrade = { throw IOException("offline") })

        val result = DefaultPayRepository(api, TEST_HOST).upgradeMembership(3, PayPeriod.WEEK)

        assertTrue((result as AppResult.Failure).error is AppError.Network)
    }
}

/** 只实现本类用到的两个接口，其余方法由 [StubStarveilApi] 兜底抛异常。 */
private class FakePayApi(
    private val groups: () -> ApiEnvelopeDto<MemberGroupCatalogDto> = { unusedPayApi() },
    private val order: () -> ApiEnvelopeDto<OrderDto> = { unusedPayApi() },
    private val status: () -> ApiEnvelopeDto<OrderStatusDto> = { unusedPayApi() },
    private val upgrade: () -> ApiEnvelopeDto<GroupUpgradeDto> = { unusedPayApi() },
) : StubStarveilApi() {

    var lastPlanId: Int? = null
    var lastPrice: String? = null
    var lastPayment: String? = null
    var lastOrderCode: String? = null
    var lastPeriodCode: String? = null
    var lastGroupId: String? = null

    override suspend fun memberGroups(): ApiEnvelopeDto<MemberGroupCatalogDto> = groups()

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

    override suspend fun upgradeGroup(
        period: String,
        groupId: String,
        orderCode: String,
    ): ApiEnvelopeDto<GroupUpgradeDto> {
        lastPeriodCode = period
        lastGroupId = groupId
        lastOrderCode = orderCode
        return upgrade()
    }
}

private fun success(catalog: MemberGroupCatalogDto) =
    ApiEnvelopeDto(code = 200, msg = "success", data = catalog)

/** 日卡 9 积分（折不出元）+ 周/月/年三档，与线上价目表同形。 */
private fun groupCatalog() = MemberGroupCatalogDto(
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
 * 新口径价目表：带 `member_plan` 真实套餐 id。
 *
 * 下单用例必须用它——只有 points 字段的回退分支不再产出可下单的 planId
 * （见 PayMapper.toPlans 的注释），拿它测下单等于测一条死路径。
 * 月卡 id=3 价 30、年卡 id=4 价 360，与上面 groupCatalog 的积分档位一一对应。
 */
private fun planCatalog() = MemberGroupCatalogDto(
    list = mapOf(
        "3" to MemberGroupDto(
            groupId = 3,
            groupName = "VIP会员",
            groupStatus = 1,
            plans = listOf(
                MemberPlanDto(planId = 3, period = "month", days = 30, priceYuan = 30.0),
                MemberPlanDto(planId = 4, period = "year", days = 365, priceYuan = 360.0),
            ),
        ),
    ),
)

/** 站点根地址只用于拼 H5 地址，测试里用保留域名，不指向真实站点。 */
private const val TEST_HOST = "https://starveil.test"

private fun unusedPayApi(): Nothing = throw UnsupportedOperationException("not used in this test")

private val JSON = "application/json".toMediaType()

/** 不是响应壳的 409 错误体：`apiCall` 只能折成 `AppError.Http`。 */
private val PRICE_MISMATCH_HTTP_BODY = "pricing mismatch".toResponseBody(JSON)

/** 响应壳形式的 409 错误体：`apiCall` 会先折成 `AppError.Business`。 */
private val PRICE_MISMATCH_ENVELOPE_BODY =
    """{"code":409,"msg":"价格已变"}""".toResponseBody(JSON)

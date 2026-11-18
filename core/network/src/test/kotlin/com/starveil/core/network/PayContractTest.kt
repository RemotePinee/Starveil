package com.starveil.core.network

import com.starveil.core.model.PayOrderState
import com.starveil.core.model.CardType
import com.starveil.core.network.mapper.toDomain
import com.starveil.core.network.mapper.toPlans
import kotlinx.coroutines.test.runTest
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import okhttp3.mockwebserver.RecordedRequest
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Assert.assertFalse
import org.junit.Before
import org.junit.Test
import retrofit2.HttpException

/**
 * 支付类接口契约。
 *
 * 五个接口全部靠路径 + 表单名区分语义：`v1.user/order` 同时是"下单"（POST `price`）
 * 与"查订单"（GET `order_code`）；`v1.user/buypopedom` 的六个字段少一个都会静默失败。
 * 所以每个方法都断言 path 与关键字段，而不是只断言返回值。
 */
class PayContractTest {

    private lateinit var server: MockWebServer
    private lateinit var api: StarveilApi

    @Before
    fun setUp() {
        server = MockWebServer()
        server.start()
        api = ApiClient(
            host = server.url("/").toString(),
            signature = ApiSignature(secret = "test-secret"),
        ).api
    }

    @After
    fun tearDown() {
        server.shutdown()
    }

    @Test
    fun `member groups without member plan rows yield no plans`() = runTest {
        server.enqueue(jsonResponse(fixture("v1_user_groups.json")))

        val catalog = requireNotNull(api.memberGroups().data)
        val vip = catalog.list.getValue("3")

        assertEquals("/icciu_api.php/v1.user/groups", pathOf(server.takeRequest()))
        // 只有 group_points_* 的老口径已经随服务端下线：没有 member_plan 行就没有可下单的套餐，
        // 页面走「后台未配置套餐」的空态，客户端不再编造 id=0 的档位
        assertEquals(0, vip.plans.size)
        assertTrue(vip.toPlans().isEmpty())
    }

    @Test
    fun `create order posts plan id with the displayed price for expiry check`() = runTest {
        server.enqueue(jsonResponse(fixture("v1_user_order.json")))

        val payUrl = server.url("/pay").toString()
        val order = requireNotNull(api.createOrder(planId = 3, payment = "alipay", price = "30").data)
            .toDomain(payUrl)

        val request = server.takeRequest()
        assertEquals("POST", request.method)
        assertEquals("/icciu_api.php/v1.user/order", pathOf(request))
        // 定价权在服务端：plan_id 必填，price 只是"客户端展示价是否过期"的比对值
        assertEquals("plan_id=3&payment=alipay&price=30", request.body.readUtf8())
        assertEquals("PAY20191120011606512230", order.orderCode)
        assertEquals("30", order.priceYuan)
        assertEquals(payUrl, order.payUrl)
    }

    @Test
    fun `pay tip keeps envelope msg and external recharge url`() = runTest {
        server.enqueue(jsonResponse(fixture("v1_user_payTip.json")))

        val envelope = api.payTip()

        assertEquals("/icciu_api.php/v1.user/payTip", pathOf(server.takeRequest()))
        // 提示文案在响应壳 msg 上，data 里只有 url
        assertEquals("充值后自动到账，请勿重复支付", envelope.msg)
        assertEquals("https://example.com/user/recharge", envelope.data?.url)
    }

    @Test
    fun `gold tip keeps withdrawal threshold and ratio`() = runTest {
        server.enqueue(jsonResponse(fixture("v1_user_goldTip.json")))

        val data = requireNotNull(api.goldTip().data)

        assertEquals("/icciu_api.php/v1.user/goldTip", pathOf(server.takeRequest()))
        assertEquals("最低提现20元", data.msg)
        assertEquals("当前可提现金额5000元，提现比例10金币=1元", data.info)
    }

    @Test
    fun `buy card posts only card pwd and maps the redeem result`() = runTest {
        server.enqueue(jsonResponse(fixture("v1_user_buy.json")))

        val envelope = api.buyCard("CARD-123456")
        val redeem = requireNotNull(envelope.data).toDomain()

        val request = server.takeRequest()
        assertEquals("POST", request.method)
        assertEquals("/icciu_api.php/v1.user/buy", pathOf(request))
        assertEquals("card_pwd=CARD-123456", request.body.readUtf8())
        // 老字段 data.msg 仍要能解析，部分调用方只看响应壳 code
        assertEquals("兑换成功", envelope.data?.msg)
        // 新字段：客户端据此按卡类型给提示（vip -> 天数，gold -> 金币）
        assertEquals(CardType.VIP, redeem.cardType)
        assertEquals(30, redeem.cardValue)
        assertEquals(3, redeem.groupId)
        assertEquals(1799999999L, redeem.membershipEnd)
    }

    @Test
    fun `buy card 400 keeps the business envelope readable`() = runTest {
        server.enqueue(
            MockResponse()
                .setResponseCode(400)
                .setHeader("Content-Type", "application/json; charset=utf-8")
                .setBody("""{"code":400,"msg":"卡密无效或已使用","data":null}"""),
        )

        val failure = runCatching { api.buyCard("BAD") }.exceptionOrNull()
        val body = requireNotNull((failure as HttpException).response()?.errorBody()).string()

        // 仓库层靠这段 body 把 HTTP 400 还原成业务错误（ApiCall.toAppError）
        assertTrue(body.contains("\"code\":400"))
        assertTrue(body.contains("卡密无效或已使用"))
    }

    @Test
    fun `buy card 409 keeps the concurrency message readable`() = runTest {
        server.enqueue(
            MockResponse()
                .setResponseCode(400)
                .setHeader("Content-Type", "application/json; charset=utf-8")
                .setBody("""{"code":409,"msg":"卡密已被使用","data":null}"""),
        )

        val failure = runCatching { api.buyCard("CARD-123456") }.exceptionOrNull()
        val body = requireNotNull((failure as HttpException).response()?.errorBody()).string()

        assertTrue(body.contains("\"code\":409"))
        assertTrue(body.contains("卡密已被使用"))
    }

    @Test
    fun `unlock episode posts vod id and a one-based episode index`() = runTest {
        // 单集解锁的唯一入口是 v1.shortPlay/unlock：旧的 v1.user/buypopedom 已下线，
        // 那个 handler 只读 group_id，客户端传的 vod_id / 集号全被丢掉，一直是 400。
        server.enqueue(
            jsonResponse(
                """{"code":200,"msg":"ok","data":{"unlocked":true,"episode_index":3,""" +
                    """"points_balance":920,"points_price":80}}""",
            ),
        )

        val unlocked = api.unlockEpisode(vodId = 101, episodeIndex = 3).data

        val request = server.takeRequest()
        assertEquals("POST", request.method)
        assertEquals("/icciu_api.php/v1.shortPlay/unlock", pathOf(request))
        val body = request.body.readUtf8()
        assertTrue(body.contains("vod_id=101"))
        assertTrue(body.contains("episode_index=3"))
        // 集号 1 起：0 会被服务端当参数错误拒掉，客户端也不能自己补位
        val result = requireNotNull(unlocked)
        assertTrue(result.unlocked)
        // N8：余额（920）与单价（80）是两个键。旧字段 `unlock_points` 名字说"消耗"、
        // 装的却是余额，按名字读会显示"扣了 920"，这里把两个键都钉住。
        assertEquals(920, result.pointsBalance)
        assertEquals(80, result.pointsPrice)
    }

    @Test
    fun `unlock response without the price keys still decodes`() = runTest {
        // 老后端只发 unlocked：缺键不能整包失败，否则一次成功的解锁在界面上变成"失败"，
        // 用户再点一次就重复扣积分。
        server.enqueue(jsonResponse("""{"code":200,"msg":"ok","data":{"unlocked":true}}"""))

        val unlocked = requireNotNull(api.unlockEpisode(vodId = 101, episodeIndex = 1).data)

        assertTrue(unlocked.unlocked)
        assertEquals(0, unlocked.pointsBalance)
        assertEquals(0, unlocked.pointsPrice)
    }

    @Test
    fun `order status query sends order code and maps the paid order`() = runTest {
        server.enqueue(jsonResponse(fixture("v1_user_order_status.json")))

        val status = requireNotNull(api.orderStatus("PAY20191120011606512230").data).toDomain()

        val request = server.takeRequest()
        assertEquals("GET", request.method)
        // 与下单同路径，只有 HTTP 方法与 query 不同
        assertEquals("/icciu_api.php/v1.user/order", pathOf(request))
        // 签名由拦截器追加，所以只断言目标参数存在，不比较整串 query
        assertEquals(
            "PAY20191120011606512230",
            request.requestUrl?.queryParameter("order_code"),
        )
        assertEquals(1, status.orderStatus)
        // 四态由模型解析：退款单（2）不能落到"已支付"
        assertEquals(PayOrderState.PAID, status.state)
        assertTrue(status.isPaid)
        assertEquals("PAY20191120011606512230", status.orderCode)
        assertEquals("30.00", status.priceYuan)
        assertEquals("alipay", status.payType)
    }

    @Test
    fun `unpaid order status is reported through the model`() = runTest {
        server.enqueue(
            jsonResponse(
                """{"code":200,"msg":"success","data":{"order_code":"PAY1","order_status":0}}""",
            ),
        )

        val status = requireNotNull(api.orderStatus("PAY1").data).toDomain()

        assertEquals(0, status.orderStatus)
        assertFalse(status.isPaid)
        assertEquals("待支付", status.statusText)
    }

    @Test
    fun `redeem plan posts plan id`() = runTest {
        server.enqueue(jsonResponse(fixture("v1_user_redeemPlan.json")))

        val envelope = api.redeemPlan(3)

        val request = server.takeRequest()
        assertEquals("POST", request.method)
        // R5：正式名，旧的 v1.user/group 别名已从服务端注册表删掉
        assertEquals("/icciu_api.php/v1.user/redeemPlan", pathOf(request))
        // 只有一个表单字段：plan_id 是 member_plan 主键，天数与积分价由服务端按套餐查
        assertEquals("plan_id=3", request.body.readUtf8())
        assertEquals("会员开通成功", envelope.data?.msg)
    }

    private fun pathOf(request: RecordedRequest): String =
        request.path.orEmpty().substringBefore('?')

    private fun jsonResponse(body: String): MockResponse = MockResponse()
        .setResponseCode(200)
        .setHeader("Content-Type", "application/json; charset=utf-8")
        .setBody(body)

    private fun fixture(name: String): String =
        checkNotNull(javaClass.getResource("/fixtures/$name")) { "缺少测试夹具：$name" }.readText()
}

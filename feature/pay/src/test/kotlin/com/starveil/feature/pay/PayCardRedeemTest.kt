package com.starveil.feature.pay

import com.starveil.core.common.AppError
import com.starveil.core.common.AppResult
import com.starveil.core.model.CardRedeem
import com.starveil.core.model.CardType
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Rule
import org.junit.Test

/**
 * 卡密兑换：单码输入、本地校验、提交与结果提示。
 *
 * 单码是产品契约：新卡 16 位 Base32，历史两段卡用 `卡号-密码` 形式粘贴，
 * 拆分在仓库层做，页面只看到一个输入框。
 */
class PayCardRedeemTest {

    /**
     * `viewModelScope` 跑在 `Dispatchers.Main` 上。JVM 测试必须替换成
     * `UnconfinedTestDispatcher`（[MainDispatcherRule] 的默认值），否则兑换成功后
     * 的 `refreshProfile()` 和断言之间是竞态：CI 上出现过 `loadCalls` 还没 +1
     * 就断言失败（PayCardRedeemTest.kt:53），本地却稳定通过。
     */
    @get:Rule
    val rule = MainDispatcherRule()

    @Test
    fun `redeem card success clears input and notifies membership days`() = runTest {
        val repository = FakePayRepository()
        val viewModel = viewModel(repository)
        viewModel.onCardCodeChange("  card-123  ")

        viewModel.redeemCard()

        val event = viewModel.events.first()
        // 提示按卡类型给天数，不再写死"会员已到账"（后端 v1.user/buy 的 data.card_type/card_value）
        assertEquals(PayEvent.Message("兑换成功，会员已延长 30 天"), event)
        // 页面只做 trim + 大写；拆分留给仓库层
        assertEquals("CARD-123", repository.lastCardCode)
        assertEquals("", viewModel.state.value.cardCode)
    }

    @Test
    fun `redeem gold card reports coins instead of membership`() = runTest {
        val repository = FakePayRepository(
            redeemResult = AppResult.Success(CardRedeem(cardType = CardType.GOLD, cardValue = 100)),
        )
        val viewModel = viewModel(repository)
        viewModel.onCardCodeChange("gold-1")

        viewModel.redeemCard()

        assertEquals(PayEvent.Message("兑换成功，获得 100 金币"), viewModel.events.first())
        assertEquals("GOLD-1", repository.lastCardCode)
    }

    @Test
    fun `redeem card refreshes the user profile once`() = runTest {
        val users = FakeUserRepository()
        val viewModel = viewModel(userRepository = users)
        // 进页时已为 Hero 读过一次会员状态；这里只关心"兑换后是否再读一次"
        val callsOnOpen = users.loadCalls
        viewModel.onCardCodeChange("card-123")

        viewModel.redeemCard()

        // 兑换后必须重读一次 v1.user/detail，会员到期/金币才是新值
        assertEquals(callsOnOpen + 1, users.loadCalls)
        assertEquals(1_799_999_999L, viewModel.state.value.profile?.memberEndTime)
    }

    @Test
    fun `too long card code is rejected without a request`() = runTest {
        val repository = FakePayRepository()
        val viewModel = viewModel(repository)
        viewModel.onCardCodeChange("A".repeat(33))

        viewModel.redeemCard()

        assertEquals(PayEvent.Message("卡密格式不正确，请核对后重试"), viewModel.events.first())
        assertNull(repository.lastCardCode)
        assertFalse(viewModel.state.value.isSubmitting)
    }

    @Test
    fun `empty card code is rejected before the request`() = runTest {
        val repository = FakePayRepository()
        val viewModel = viewModel(repository)

        viewModel.redeemCard()

        assertEquals(PayEvent.Message("请输入卡密"), viewModel.events.first())
        assertNull(repository.lastCardCode)
    }

    @Test
    fun `redeem failure keeps backend message`() = runTest {
        val repository = FakePayRepository(
            redeemResult = AppResult.Failure(AppError.Business(409, "卡密已被使用")),
        )
        val viewModel = viewModel(repository)
        viewModel.onCardCodeChange("CARD-409")

        viewModel.redeemCard()

        assertEquals(PayEvent.Message("卡密已被使用"), viewModel.events.first())
        // 失败不清输入框，用户还能核对卡密
        assertEquals("CARD-409", viewModel.state.value.cardCode)
    }
}

private fun viewModel(
    repository: FakePayRepository = FakePayRepository(),
    userRepository: FakeUserRepository = FakeUserRepository(),
    authRepository: FakePayAuthRepository = FakePayAuthRepository(),
    args: PayArgs = PayArgs(),
) = PayViewModel(
    payRepository = repository,
    startupRepository = FakeStartupRepository(),
    userRepository = userRepository,
    authRepository = authRepository,
    args = args,
)

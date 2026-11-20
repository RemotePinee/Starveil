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
import org.junit.Test

/**
 * 卡密兑换：两段输入（卡号 + 卡密）、本地校验、提交与结果提示。
 *
 * 单独成类是因为 `PayViewModelTest` 已经贴着 detekt 的 LargeClass 上限；
 * 卡密这条链路和下单/查单无关，拆开也更接近"一个类测一件事"。
 */
class PayCardRedeemTest {

    @Test
    fun `redeem card success clears both inputs and notifies membership days`() = runTest {
        val repository = FakePayRepository()
        val viewModel = viewModel(repository)
        viewModel.onCardNoChange("  card-123  ")
        viewModel.onCardPwdChange("  pwd-1  ")

        viewModel.redeemCard()

        val event = viewModel.events.first()
        // 提示按卡类型给天数，不再写死"会员已到账"（后端 v1.user/buy 的 data.card_type/card_value）
        assertEquals(PayEvent.Message("兑换成功，会员已延长 30 天"), event)
        // 两个字段都 trim 后原样提交：卡号定位、密码校验，不在客户端改写输入
        assertEquals("card-123", repository.lastCardNo)
        assertEquals("pwd-1", repository.lastCardPwd)
        assertEquals("", viewModel.state.value.cardNo)
        assertEquals("", viewModel.state.value.cardPwd)
    }

    @Test
    fun `redeem gold card reports coins instead of membership`() = runTest {
        val repository = FakePayRepository(
            redeemResult = AppResult.Success(CardRedeem(cardType = CardType.GOLD, cardValue = 100)),
        )
        val viewModel = viewModel(repository)
        viewModel.onCardNoChange("gold-1")
        viewModel.onCardPwdChange("pwd-1")

        viewModel.redeemCard()

        assertEquals(PayEvent.Message("兑换成功，获得 100 金币"), viewModel.events.first())
        assertEquals("gold-1", repository.lastCardNo)
    }

    @Test
    fun `redeem card refreshes the user profile once`() = runTest {
        val users = FakeUserRepository()
        val viewModel = viewModel(userRepository = users)
        // 进页时已为 Hero 读过一次会员状态；这里只关心"兑换后是否再读一次"
        val callsOnOpen = users.loadCalls
        viewModel.onCardNoChange("card-123")
        viewModel.onCardPwdChange("pwd-1")

        viewModel.redeemCard()

        // 兑换后必须重读一次 v1.user/detail，会员到期/金币才是新值
        assertEquals(callsOnOpen + 1, users.loadCalls)
        assertEquals(1_799_999_999L, viewModel.state.value.profile?.memberEndTime)
    }

    @Test
    fun `too long card fields are rejected without a request`() = runTest {
        val repository = FakePayRepository()
        val viewModel = viewModel(repository)
        viewModel.onCardNoChange("A".repeat(33))
        viewModel.onCardPwdChange("pwd-1")

        viewModel.redeemCard()

        assertEquals(PayEvent.Message("卡号或卡密格式不正确，请核对后重试"), viewModel.events.first())
        assertNull(repository.lastCardNo)
        assertFalse(viewModel.state.value.isSubmitting)
    }

    @Test
    fun `missing card password is rejected before the request`() = runTest {
        val repository = FakePayRepository()
        val viewModel = viewModel(repository)
        viewModel.onCardNoChange("123456789012")

        viewModel.redeemCard()

        assertEquals(PayEvent.Message("请输入卡密"), viewModel.events.first())
        assertNull(repository.lastCardNo)
    }

    @Test
    fun `redeem failure keeps backend message`() = runTest {
        val repository = FakePayRepository(
            redeemResult = AppResult.Failure(AppError.Business(409, "卡密已被使用")),
        )
        val viewModel = viewModel(repository)
        viewModel.onCardNoChange("CARD-409")
        viewModel.onCardPwdChange("pwd-1")

        viewModel.redeemCard()

        assertEquals(PayEvent.Message("卡密已被使用"), viewModel.events.first())
        // 失败不清输入框，用户还能核对卡号
        assertEquals("CARD-409", viewModel.state.value.cardNo)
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

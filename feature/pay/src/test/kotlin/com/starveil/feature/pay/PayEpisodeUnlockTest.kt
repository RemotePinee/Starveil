package com.starveil.feature.pay

import kotlinx.coroutines.flow.first
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test

/**
 * 单集买断成功的一次性信号：支付页靠它自动返回播放页。
 *
 * 单开一个测试类而不是塞进 [PayViewModelTest]：那边已经贴着 detekt 的类体积上限，
 * 再塞两条用例会让整个文件红在 `LargeClass` 上。
 */
class PayEpisodeUnlockTest {

    /** `viewModelScope` 跑在 Main 上，JVM 测试必须换主调度器（同 PayViewModelTest）。 */
    @get:Rule
    val rule = MainDispatcherRule()

    @Test
    fun `episode purchase raises the unlock signal once`() = runTest {
        val viewModel = episodeViewModel()

        viewModel.buyEpisode()

        assertEquals(PayEvent.Message("购买成功，可以继续观看"), viewModel.events.first())
        // 成功那一刻置起：导航层靠它 popBackStack 回播放页并重取播放地址
        assertTrue(viewModel.state.value.episodeUnlocked)

        // 导航层消费后必须是 false：常驻的信号会让转屏 / 重进支付页再返回一次
        viewModel.consumeEpisodeUnlocked()
        assertFalse(viewModel.state.value.episodeUnlocked)

        // 再买一集还能重新置起：信号是"本单已成功"，不是"一辈子只成功一次"
        viewModel.buyEpisode()
        assertEquals(PayEvent.Message("购买成功，可以继续观看"), viewModel.events.first())
        assertTrue(viewModel.state.value.episodeUnlocked)
    }

    @Test
    fun `membership purchase never raises the unlock signal`() = runTest {
        val viewModel = PayViewModel(
            payRepository = FakePayRepository(),
            startupRepository = FakeStartupRepository(),
            authRepository = FakePayAuthRepository(),
        )
        viewModel.onPaymentSelected("wechat")

        viewModel.submit()

        assertTrue(viewModel.events.first() is PayEvent.OpenPayment)
        // 会员买完要留在本页看订单结果，不能被"单集成功自动返回"带走
        assertFalse(viewModel.state.value.episodeUnlocked)
    }

    private fun episodeViewModel() = PayViewModel(
        payRepository = FakePayRepository(),
        startupRepository = FakeStartupRepository(),
        authRepository = FakePayAuthRepository(),
        args = PayArgs(mode = PayMode.EPISODE, vodId = 101, episodeNumber = 3),
    )
}

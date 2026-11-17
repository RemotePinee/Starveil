package com.starveil.app.navigation

import androidx.lifecycle.SavedStateHandle
import com.starveil.feature.pay.RESULT_EPISODE_UNLOCKED
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * 支付页买完怎么走：只有单集买断成功才自动返回。
 *
 * 会员/充值买完必须留在支付页看订单结果（Hero 已开通、订单区块可兑换），
 * 这条判断错了会让用户看不到自己刚买到的东西。
 */
class EpisodeUnlockResultTest {

    @Test
    fun `leaves only when an episode purchase succeeded`() {
        assertTrue(shouldLeaveAfterPurchase(isEpisodeMode = true, unlocked = true))
        // 单集还没成功：留在本页继续尝试
        assertFalse(shouldLeaveAfterPurchase(isEpisodeMode = true, unlocked = false))
    }

    @Test
    fun `membership mode never leaves on its own`() {
        assertFalse(shouldLeaveAfterPurchase(isEpisodeMode = false, unlocked = false))
        // 会员模式即便状态里残留了单集的信号也不能自动返回
        assertFalse(shouldLeaveAfterPurchase(isEpisodeMode = false, unlocked = true))
    }

    @Test
    fun `saved state hands the unlock over only once`() {
        val handle = SavedStateHandle()
        // 两个播放入口都靠这条 StateFlow 订阅（见 rememberEpisodeUnlockSignal）
        val unlocked = handle.getStateFlow(RESULT_EPISODE_UNLOCKED, false)
        // 进页首帧没有信号
        assertFalse(unlocked.value)

        // 支付页在 pop 之前写回上一页
        handle[RESULT_EPISODE_UNLOCKED] = true
        assertTrue(unlocked.value)

        // 播放页读完立刻清掉：转屏 / 再次进页不会把同一单再播一次重取地址
        handle.clearEpisodeUnlocked()
        assertFalse(unlocked.value)
    }
}

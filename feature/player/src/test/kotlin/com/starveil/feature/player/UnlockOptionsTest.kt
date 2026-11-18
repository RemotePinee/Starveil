package com.starveil.feature.player

import com.starveil.core.model.TrySeeAccess
import com.starveil.core.model.TrySeeGate
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * 解锁浮层的出口与文案：带价、没配价、服务端明确关掉积分、免费集。
 *
 * 按钮位置与配色不在这里测（那要 Compose 测试），这里锁的是"给不给按钮"和"按钮写什么"，
 * 两件事正好都落在 [UnlockOptions] 与 [pointsUnlockLabel] 这一层，不需要设备。
 */
class UnlockOptionsTest {

    @Test
    fun `priced episode puts the price in the button`() {
        val options = TrySeeGate(
            access = TrySeeAccess.NEED_PAY,
            trySeeSeconds = 0,
            canRedeemPoints = true,
            pointsPrice = 80,
        ).unlockOptions()

        assertTrue(options.canRedeemPoints)
        // 按片定价后同一部剧 50、另一部 80：数字必须在用户点之前就看得见
        assertEquals("80 积分兑换本集", pointsUnlockLabel(options.pointsPrice))
    }

    @Test
    fun `unpriced episode keeps the plain label`() {
        // 老后端只回能力位、不回单价：按钮还在，只是不带数字
        assertEquals("积分兑换本集", pointsUnlockLabel(0))
    }

    @Test
    fun `explicit can points false leaves no points exit`() {
        // 后端对没配价的片子明确下发 can_points=0，这里的 false 就是"没有积分入口"，
        // 不能因为 pointsPrice 缺省再看一眼别的字段把按钮补回来
        val options = TrySeeGate(
            access = TrySeeAccess.NEED_PAY,
            trySeeSeconds = 90,
            canRedeemPoints = false,
            pointsPrice = 0,
        ).unlockOptions()

        assertFalse(options.canRedeemPoints)
    }

    @Test
    fun `free episode has no unlock exit at all`() {
        val options = TrySeeGate(access = TrySeeAccess.FREE, trySeeSeconds = 0).unlockOptions()

        assertFalse(options.canUpgrade)
        assertFalse(options.canRedeemPoints)
        assertFalse(options.canWatchAd)
    }

    @Test
    fun `ad exit still waits for a ready creative`() {
        val gate = TrySeeGate(access = TrySeeAccess.NEED_VIP, trySeeSeconds = 60, canWatchAd = true)

        assertTrue(gate.unlockOptions(adReady = true).canWatchAd)
        assertFalse(gate.unlockOptions(adReady = false).canWatchAd)
    }
}

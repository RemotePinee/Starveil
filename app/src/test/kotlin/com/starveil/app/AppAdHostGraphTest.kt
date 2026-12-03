package com.starveil.app

import com.starveil.app.ads.NoopAdProvider
import com.starveil.core.common.ad.AdPlacement
import com.starveil.core.common.ad.AdPlacements
import org.junit.Assert
import org.junit.Test

/**
 * 校验广告宿主与网关生命周期的核心不变量：
 * 1. 开屏页晚于主页调 detach 时不得误清空当前主页宿主；
 * 2. 相同广告位配置重复下发时不重建网关（保留已预加载缓存）。
 */
class AppAdHostGraphTest {

    @Test
    fun `detach ignores stale host after newer host attached`() {
        val splash = Any()
        val main = Any()
        val slot = ActiveHostSlot<Any>()

        slot.attach(splash)
        slot.attach(main)
        slot.detach(splash)

        Assert.assertSame(main, slot.current)

        slot.detach(main)
        Assert.assertNull(slot.current)
    }

    @Test
    fun `updateAdPlacements skips rebuild when placements unchanged`() {
        var buildCount = 0
        val graph = AppAdHostGraph { _, _ ->
            buildCount++
            NoopAdProvider()
        }
        val placements = AdPlacements(
            banner = AdPlacement(enabled = true, title = "Banner", imageUrl = "https://cdn.example.com/a.jpg"),
        )

        graph.updateAdPlacements(placements)
        graph.updateAdPlacements(placements)
        Assert.assertEquals(1, buildCount)

        graph.refreshAdGateway()
        Assert.assertEquals(2, buildCount)
    }
}

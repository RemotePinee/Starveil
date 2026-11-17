package com.starveil.core.model

import org.junit.Assert.assertEquals
import org.junit.Test

/**
 * 弹幕时间轴换算。
 *
 * 服务端 `danmaku_time`（列表）与发送参数 `at` 都是秒、可带小数，客户端内部统一用毫秒。
 * 这条规则以前散在发送表单、列表映射、官方弹幕映射三处各乘各的，收敛成两个函数之后
 * 要把它钉住：谁再把 `/ 1000f` 和 `* 1000` 写回去，往返用例会先红。
 */
class DanmuRulesTest {

    @Test
    fun `秒转毫秒保留毫秒精度并夹住负数`() {
        assertEquals(12_345L, danmuAtSecondsToMillis(12.345))
        assertEquals(0L, danmuAtSecondsToMillis(0.0))
        // 脏数据：历史行里出现过负的时间点，弹幕只可能落在片头之后
        assertEquals(0L, danmuAtSecondsToMillis(-3.0))
    }

    @Test
    fun `毫秒转秒与反向往返一致`() {
        assertEquals(12.345, danmuAtMillisToSeconds(12_345L), 0.0)
        assertEquals(0.0, danmuAtMillisToSeconds(-1L), 0.0)
        // 整数秒、整半秒也要能原样回来（浮点误差不许随往返放大）
        assertEquals(91_200L, danmuAtSecondsToMillis(danmuAtMillisToSeconds(91_200L)))
        assertEquals(1_500L, danmuAtSecondsToMillis(danmuAtMillisToSeconds(1_500L)))
    }
}

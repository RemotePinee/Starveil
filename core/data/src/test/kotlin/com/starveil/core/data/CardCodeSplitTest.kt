package com.starveil.core.data

import org.junit.Assert.assertEquals
import org.junit.Test

// 单码模型下用户只输入一个卡密；历史两段卡用显式分隔符兼容。
// 拆错会把 16 位新卡截成两段，服务端查不到卡号。
class CardCodeSplitTest {

    @Test
    fun `single code stays as card no with empty password`() {
        assertEquals("ABC234DEF567" to "", splitCardCode("  abc234def567  "))
    }

    @Test
    fun `legacy code splits on dash or whitespace`() {
        assertEquals("ABC234" to "PWD1", splitCardCode("abc234-pwd1"))
        assertEquals("ABC234" to "PWD1", splitCardCode("ABC234 pwd1"))
    }

    @Test
    fun `more than two parts is treated as one code`() {
        assertEquals("A-B-C" to "", splitCardCode("A-B-C"))
    }
}

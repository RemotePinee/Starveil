package com.starveil.core.model

import org.junit.Assert.assertEquals
import org.junit.Test

/** 续费到期日的口径：在剩余时长上顺延，不为过去的时间付费。 */
class MemberRenewalTest {

    private val now = 1_800_000_000L

    @Test
    fun `active member extends from the current expiry`() {
        val current = now + 10 * DAY
        assertEquals(now + 40 * DAY, renewalEndTime(current, days = 30, nowSeconds = now))
    }

    @Test
    fun `expired member starts from now instead of the past`() {
        val expired = now - 100 * DAY
        assertEquals(now + 30 * DAY, renewalEndTime(expired, days = 30, nowSeconds = now))
    }

    @Test
    fun `missing expiry starts from now`() {
        assertEquals(now + 7 * DAY, renewalEndTime(0, days = 7, nowSeconds = now))
    }

    @Test
    fun `non positive days never shortens the membership`() {
        val current = now + 5 * DAY
        assertEquals(current, renewalEndTime(current, days = 0, nowSeconds = now))
        assertEquals(now, renewalEndTime(0, days = 0, nowSeconds = now))
    }

    @Test
    fun `date label is empty for missing expiry`() {
        assertEquals("", memberDateLabel(0))
        assertEquals("", memberDateLabel(-1))
    }

    private companion object {
        const val DAY = 86_400L
    }
}

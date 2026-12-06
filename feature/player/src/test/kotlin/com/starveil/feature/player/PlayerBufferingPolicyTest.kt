package com.starveil.feature.player

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

/**
 * 正剧缓冲呈现与卡死超时判定测试：确保首帧前、播放中微抖动、播放中真缓冲、暂停四类状态严格分离。
 */
class PlayerBufferingPolicyTest {

    @Test
    fun `未缓冲或用户暂停时一律不显示缓冲遮挡`() {
        assertEquals(
            BufferingVisual.None,
            bufferingVisualOf(isBuffering = false, isPlaying = true, hasStarted = false, debouncedMidBuffering = true),
        )
        assertEquals(
            BufferingVisual.None,
            bufferingVisualOf(isBuffering = true, isPlaying = false, hasStarted = false, debouncedMidBuffering = true),
        )
        assertEquals(
            BufferingVisual.None,
            bufferingVisualOf(isBuffering = true, isPlaying = false, hasStarted = true, debouncedMidBuffering = true),
        )
    }

    @Test
    fun `首帧未出时立即显示不透明加载遮罩，已出画面后防抖期内不闪烁`() {
        assertEquals(
            BufferingVisual.StartupVeil,
            bufferingVisualOf(isBuffering = true, isPlaying = true, hasStarted = false, debouncedMidBuffering = false),
        )
        assertEquals(
            BufferingVisual.None,
            bufferingVisualOf(isBuffering = true, isPlaying = true, hasStarted = true, debouncedMidBuffering = false),
        )
        assertEquals(
            BufferingVisual.MidPlaybackPill,
            bufferingVisualOf(isBuffering = true, isPlaying = true, hasStarted = true, debouncedMidBuffering = true),
        )
    }

    @Test
    fun `首帧前按 10 秒、播放中途按 12 秒判卡死，暂停时不报卡死`() {
        assertNull(stallTimeoutMsOf(isBuffering = false, isPlaying = true, durationMs = 0L))
        assertNull(stallTimeoutMsOf(isBuffering = false, isPlaying = true, durationMs = 60_000L))
        assertEquals(STARTUP_STALL_MS, stallTimeoutMsOf(isBuffering = true, isPlaying = false, durationMs = 0L))
        assertEquals(STARTUP_STALL_MS, stallTimeoutMsOf(isBuffering = true, isPlaying = true, durationMs = 0L))
        assertEquals(REBUFFER_STALL_MS, stallTimeoutMsOf(isBuffering = true, isPlaying = true, durationMs = 60_000L))
        assertNull(stallTimeoutMsOf(isBuffering = true, isPlaying = false, durationMs = 60_000L))
    }
}

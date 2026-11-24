package com.starveil.feature.player

import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import com.starveil.core.model.PlaybackPhase
import com.starveil.core.model.TrySeeAccess

/**
 * 试看闸门的"解锁后恢复"行为。
 *
 * 单独一个类而不是塞进 [PlayerViewModelTest]：那边已经贴着 LargeClass 的 200 行上限，
 * 而这块是"拦截 → 解锁 → 续播"一条独立链路，自己站得住。
 */
@OptIn(ExperimentalCoroutinesApi::class)
class PlayerTrialResumeTest {

    @Test
    fun `unlock resumes from the position the trial stopped at`() = runTest {
        // 试看到点被拦时位置已经记进 lastKnownPositionMs（onProgress 先记账再判闸门），
        // 解锁后重起必须把播放点定回原位。CDN 关的部署里客户端这一层是唯一的拦截，
        // 解锁回来若从 0 开始，用户等于把刚看完的试看段又看一遍。
        val url = "https://cdn.example.com/t.m3u8"
        val probe = ScriptedProbe(mapOf(0 to listOf(url, url)))
        val viewModel = playerViewModel(probe, access = TrySeeAccess.NEED_VIP, trySeeSeconds = 360)

        viewModel.start()
        advanceUntilIdle()
        viewModel.onProgress(positionMs = 361_000L, durationMs = 1_200_000L, isPlaying = true)
        assertTrue(viewModel.state.value.phase is PlaybackPhase.Blocked)

        viewModel.updateAccess(TrySeeAccess.FREE, 0)
        advanceUntilIdle()

        assertTrue(viewModel.state.value.phase is PlaybackPhase.Playing)
        // 361 秒：拦截发生在越过窗口的第一个进度回调上，续播点就是这个位置
        assertEquals(361_000L, viewModel.state.value.pendingSeekMs)
    }

    @Test
    fun `seeking past trial window immediately blocks playback without delay`() = runTest {
        val url = "https://cdn.example.com/t.m3u8"
        val probe = ScriptedProbe(mapOf(0 to listOf(url, url)))
        val viewModel = playerViewModel(probe, access = TrySeeAccess.NEED_VIP, trySeeSeconds = 360)

        viewModel.start()
        advanceUntilIdle()
        assertTrue(viewModel.state.value.phase is PlaybackPhase.Playing)

        val blocked = viewModel.onSeekTo(400_000L)
        assertTrue(blocked)
        assertTrue(viewModel.state.value.phase is PlaybackPhase.Blocked)
        org.junit.Assert.assertFalse(viewModel.state.value.isPlaying)
    }
}

package com.starveil.feature.player

import com.starveil.core.common.AppResult
import com.starveil.core.model.PlaySource
import com.starveil.core.model.PlayUrl
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Test

/**
 * 合并后的竖屏短剧：同一部剧可能带多条线路，退役线路（urls=[]）保留在列表里。
 *
 * 竖屏页没有换源入口，选错一条就是整页黑屏，所以这里验证选源、弹幕 sid 与进度下标。
 */
@OptIn(ExperimentalCoroutinesApi::class)
class VerticalMultiLineTest {

    @Test
    fun `merged short play skips the retired line and keeps its own sid`() = runTest {
        val playerInfo = shortPlayVod().playSources.first().playerInfo
        val vod = shortPlayVod().copy(
            playSources = listOf(
                // 退役线路：服务端保留行但 urls=[]，不能被选中
                PlaySource(index = 0, name = "退役", episodes = emptyList(), playerInfo = playerInfo, sid = 0),
                PlaySource(
                    index = 1,
                    name = "直链",
                    episodes = listOf(
                        PlayUrl(episodeNumber = 1, title = "第1集", url = "https://cdn.example.com/dj-1.m3u8"),
                    ),
                    playerInfo = playerInfo,
                    sid = 7,
                ),
            ),
        )
        val danmu = FakeDanmuSource()
        val sink = RecordingProgressSink()
        val clock = FakeClock()
        val viewModel = verticalViewModel(
            result = AppResult.Success(vod),
            deps = playerDeps(clock = clock, sink = sink, danmuSource = danmu),
            danmuEnabled = true,
        )
        advanceUntilIdle()

        // 选集与起播都来自第二条线路，而不是下标 0 的退役行
        assertEquals(1, viewModel.state.value.episodes.size)
        assertEquals("https://cdn.example.com/dj-1.m3u8", viewModel.state.value.playingUrl)

        clock.advanceTo(30_000)
        viewModel.onProgress(positionMs = 30_000, durationMs = 90_000, isPlaying = true)
        advanceUntilIdle()

        // 弹幕按 sid、进度按下标，各自取实际选中的线路
        assertEquals(7, danmu.loads.first().target.sid)
        assertEquals(1, sink.reports.first().sourceIndex)
    }
}

package com.starveil.core.model

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * 多线路选源：退役线路（urls=[]）不参与选择，付费墙清空地址时仍要落回有剧集的线路。
 *
 * 合并后服务端会保留退役线路的空行，选错一条就是整页空选集。
 */
class SourceSelectionTest {

    @Test
    fun `retired line is skipped when no preferred index is given`() {
        val vod = vodOf(
            line(index = 0, sid = 0, episodes = emptyList()),
            line(index = 1, sid = 1, episodes = episodes("https://cdn/1.m3u8")),
        )

        assertEquals(1, vod.defaultSourceIndex())
        assertEquals(listOf(1), vod.lineSources().map { it.index })
    }

    @Test
    fun `retired preferred index falls back to the first playable line`() {
        val vod = vodOf(
            line(index = 0, sid = 0, episodes = emptyList()),
            line(index = 1, sid = 1, episodes = episodes("")),
            line(index = 2, sid = 2, episodes = episodes("https://cdn/2.m3u8")),
        )

        // 观看记录带来的下标 0 已经退役：换第一条有地址的线路（2），不是第一条有剧集的（1）
        assertEquals(2, vod.defaultSourceIndex(preferred = 0))
        assertEquals(1, vod.defaultSourceIndex(preferred = 1))
    }

    @Test
    fun `paywalled vod with no addresses falls back to the first line with episodes`() {
        val vod = vodOf(
            line(index = 0, sid = 0, episodes = emptyList()),
            line(index = 1, sid = 1, episodes = episodes("")),
        )

        // 地址被付费墙清空不是"线路退役"，必须还能选中这条线路，解锁后才播得起来
        assertEquals(1, vod.defaultSourceIndex())
        assertTrue(vod.playSources[1].episodes.isNotEmpty())
    }

    @Test
    fun `vod without any episode returns no default index`() {
        val vod = vodOf(line(index = 0, sid = 0, episodes = emptyList()))

        assertEquals(-1, vod.defaultSourceIndex())
        assertTrue(vod.lineSources().isEmpty())
    }
}

private fun vodOf(vararg sources: PlaySource): Vod = Vod(
    id = 1,
    name = "测试影片",
    poster = null,
    remarks = null,
    year = null,
    area = null,
    score = null,
    blurb = null,
    playSources = sources.toList(),
)

private fun line(index: Int, sid: Int, episodes: List<PlayUrl>): PlaySource = PlaySource(
    index = index,
    name = "线路$index",
    episodes = episodes,
    playerInfo = PlayerInfo(
        parseTargets = emptyList(),
        directLinkPatterns = emptyList(),
        headerPatterns = emptyList(),
        headers = emptyMap(),
    ),
    sid = sid,
)

private fun episodes(url: String): List<PlayUrl> = listOf(
    PlayUrl(episodeNumber = 1, title = "第1集", url = url),
)

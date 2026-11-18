package com.starveil.feature.player

import com.starveil.core.model.Vod
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * 「这次起播要不要送解析站」。
 *
 * 两种来源的判据不能混：后台配了这条线路（has_player）时 `need_parse` 是权威口径，
 * 关掉就该直链播；没有配置时才轮到 URL 正则兜底。
 * 之前只认正则，运营在后台关掉解析完全没效果——地址不是那种一眼能认出的直链，
 * 就仍然被塞进解析站，播放页一直转圈。
 */
class PlayerNeedsParseTest {

    /** 以 [sampleVod] 为底，把第一条线路改成本用例需要的形态。 */
    private fun vod(
        needParse: Boolean,
        hasPlayer: Boolean,
        url: String = "https://cdn.example.com/ep1.m3u8",
        patterns: List<String> = listOf("""\.m3u8"""),
    ): Vod {
        val base = sampleVod(directLinkPatterns = patterns, firstEpisodeUrl = url)
        val source = base.playSources.first().copy(
            hasPlayer = hasPlayer,
            needParse = needParse,
            parseUrl = "https://parse.example.com/?url=",
        )
        return base.copy(playSources = listOf(source))
    }

    // 会话按生产路径构造：解析线路与直链正则都在 session.playerInfo 上
    private fun needsParse(vod: Vod): Boolean = needsParse(vod, initialSessionOf(vod, 0, 0))

    @Test
    fun `配了线路且关掉解析时直链播，不看正则`() {
        // 地址故意不是 .m3u8：按老逻辑会被送去解析，这正是运营遇到的场景
        val target = vod(needParse = false, hasPlayer = true, url = "https://cdn.example.com/play/9.html")
        assertFalse(needsParse(target))
    }

    @Test
    fun `配了线路且打开解析时走解析`() {
        assertTrue(needsParse(vod(needParse = true, hasPlayer = true)))
    }

    @Test
    fun `开了解析但没配解析地址时按直链播`() {
        val base = sampleVod(firstEpisodeUrl = "https://cdn.example.com/play/9.html")
        val source = base.playSources.first().copy(
            hasPlayer = true,
            needParse = true,
            parseUrl = "",
            parseJsonUrl = "",
        )
        // 全站兜底列表也要清空：有它的时候"没配线路地址"仍然可以走全站解析
        val noFallback = source.copy(
            playerInfo = source.playerInfo.copy(parseTargets = emptyList()),
        )
        val broken = base.copy(playSources = listOf(noFallback))

        // 没有任何可尝试的解析入口：再走解析只会"全部 0 条线路解析失败"
        assertFalse(needsParse(broken))
    }

    @Test
    fun `没配线路时仍按正则兜底`() {
        // 老后端没有 vodplayer 配置：直链照样直接播
        assertFalse(needsParse(vod(needParse = false, hasPlayer = false)))
        // 不是直链形态 → 送解析站
        val html = vod(needParse = false, hasPlayer = false, url = "https://site.example.com/v/1.html")
        assertTrue(needsParse(html))
    }
}

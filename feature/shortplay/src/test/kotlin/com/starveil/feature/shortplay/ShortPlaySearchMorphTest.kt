package com.starveil.feature.shortplay

import androidx.compose.ui.graphics.Color
import com.starveil.core.model.ShortPlay
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** 顶部搜索形变曲线、标题关键词高亮与候选元信息的边界用例。 */
class ShortPlaySearchMorphTest {

    @Test
    fun `content reveal stays hidden during initial expansion and clamps overshoot`() {
        assertEquals(0f, searchContentReveal(-0.2f), 0f)
        assertEquals(0f, searchContentReveal(0f), 0f)
        assertEquals(0f, searchContentReveal(0.35f), 0f)
        assertTrue(searchContentReveal(0.675f) in 0.45f..0.55f)
        assertEquals(1f, searchContentReveal(1f), 0f)
        assertEquals(1f, searchContentReveal(1.15f), 0f)
    }

    @Test
    fun `header chrome fades completely before pill sweeps across text`() {
        assertEquals(1f, headerChromeFade(-0.1f), 0f)
        assertEquals(1f, headerChromeFade(0f), 0f)
        assertTrue(headerChromeFade(0.25f) in 0.4f..0.5f)
        assertEquals(0f, headerChromeFade(0.5f), 0f)
        assertEquals(0f, headerChromeFade(1f), 0f)
        assertEquals(0f, headerChromeFade(1.2f), 0f)
    }

    @Test
    fun `highlightTitle highlights all case-insensitive matches and ignores blank queries`() {
        val accent = Color(0xFF25CEE8)
        assertTrue(highlightTitle("无敌废世子", "   ", accent).spanStyles.isEmpty())
        assertTrue(highlightTitle("", "世子", accent).spanStyles.isEmpty())

        val single = highlightTitle("重生归来，世子妃虐翻王府", "世子", accent)
        assertEquals(1, single.spanStyles.size)
        assertEquals(5, single.spanStyles[0].start)
        assertEquals(7, single.spanStyles[0].end)
        assertEquals(accent, single.spanStyles[0].item.color)

        val multi = highlightTitle("AI世子与ai王妃", "ai", accent)
        assertEquals(2, multi.spanStyles.size)
        assertEquals(0, multi.spanStyles[0].start)
        assertEquals(5, multi.spanStyles[1].start)
    }

    @Test
    fun `candidateMetaText deduplicates categories and omits zero episodes`() {
        val play = ShortPlay(
            id = 1,
            title = "无敌废世子",
            cover = null,
            episodeCount = 0,
            freeEpisodes = 0,
            category = "武侠",
            blurb = "简介",
            categoryParent = "红果真人剧",
        )
        assertEquals("红果真人剧 · 武侠", candidateMetaText(play))
        assertEquals("红果真人剧 · 武侠 · 共60集", candidateMetaText(play.copy(episodeCount = 60)))
        assertEquals("武侠", candidateMetaText(play.copy(categoryParent = "武侠")))
        assertEquals("", candidateMetaText(play.copy(categoryParent = null, category = " ")))
    }
}

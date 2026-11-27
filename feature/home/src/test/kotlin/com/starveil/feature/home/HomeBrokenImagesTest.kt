package com.starveil.feature.home

import com.starveil.core.model.ContinueWatching
import com.starveil.core.model.HomeBanner
import com.starveil.core.model.HomeBlock
import com.starveil.core.model.HomeLink
import com.starveil.core.model.LiveChannel
import com.starveil.core.model.Topic
import com.starveil.core.model.Vod
import com.starveil.core.model.VodType
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class HomeBrokenImagesTest {

    @Test
    fun `banners and vods exclude blank and failed image urls`() {
        val broken = HomeBrokenImages()
        broken.markFailed("https://img/fail.jpg")

        val banners = listOf(
            HomeBanner(1, "blank", "", "", 1, ""),
            HomeBanner(2, "failed", "", "https://img/fail.jpg", 2, ""),
            HomeBanner(3, "ok", "", "https://img/ok.jpg", 3, ""),
        )
        assertEquals(listOf(3), visibleBanners(banners, broken).map { it.id })

        val vods = listOf(
            sampleVod(1, ""),
            sampleVod(2, "https://img/fail.jpg"),
            sampleVod(3, "https://img/ok.jpg"),
        )
        assertEquals(listOf(3), visibleVods(vods, broken).map { it.id })
    }

    @Test
    fun `links and blocks exclude failed covers and drop empty blocks`() {
        val broken = HomeBrokenImages()
        broken.markFailed("https://img/fail.jpg")
        val vods = listOf(sampleVod(2, "https://img/fail.jpg"), sampleVod(3, "https://img/ok.jpg"))

        val links = listOf(
            HomeLink("文字卡", "", "", "url", 0, "https://a"),
            HomeLink("破图卡", "", "https://img/fail.jpg", "url", 0, "https://b"),
            HomeLink("正常卡", "", "https://img/ok.jpg", "url", 0, "https://c"),
        )
        assertEquals(listOf("文字卡", "正常卡"), visibleLinks(links, broken).map { it.title })

        val filteredBlocks = visibleBlocks(
            listOf(
                HomeBlock(1, "全坏区块", "", "row", listOf(sampleVod(2, "https://img/fail.jpg"))),
                HomeBlock(2, "正常区块", "", "row", vods),
            ),
            broken,
        )
        assertEquals(listOf(2), filteredBlocks.map { it.id })
        assertEquals(listOf(3), filteredBlocks.single().vods.map { it.id })
    }

    @Test
    fun `topics lives and continue watching exclude failed covers`() {
        val broken = HomeBrokenImages()
        broken.markFailed("https://img/fail.jpg")

        val topics = listOf(
            Topic("1", "空图", null, null, null),
            Topic("2", "坏图", "https://img/fail.jpg", null, null),
            Topic("3", "好图", "https://img/ok.jpg", null, null),
        )
        assertEquals(listOf("3"), visibleTopics(topics, broken).map { it.id })

        val lives = listOf(
            LiveChannel(1, "坏台", "https://img/fail.jpg", null),
            LiveChannel(2, "好台", "https://img/ok.jpg", null),
        )
        assertEquals(listOf(2L), visibleLives(lives, broken).map { it.id })

        val history = listOf(
            ContinueWatching(1, "a", "https://img/ok.jpg", "", 0, 0, 10, 1),
            ContinueWatching(2, "b", "https://img/ok.jpg", "https://img/fail.jpg", 0, 0, 10, 1),
        )
        assertEquals(listOf(1), visibleContinueWatching(history, broken).map { it.vodId })
    }

    @Test
    fun `clear restores previously failed urls on refresh`() {
        val broken = HomeBrokenImages()
        broken.markFailed("https://img/flaky.jpg")
        assertFalse(broken.isUsable("https://img/flaky.jpg"))

        broken.clear()
        assertTrue(broken.isUsable("https://img/flaky.jpg"))
    }

    @Test
    fun `gridFilled repacks valid covers cleanly and drops only incomplete remainder`() {
        val list = (1..11).map { sampleVod(it, "https://img/$it.jpg") }
        assertEquals(9, gridFilled(list, columns = 3).size)
        assertEquals(2, gridFilled(list.take(2), columns = 3).size)
    }

    @Test
    fun `resolveBlockMoreTarget aligns block category from tab, title, or uniform item type`() {
        val types = listOf(VodType(id = 4, name = "电影"), VodType(id = 6, name = "动漫"))
        val byTab = resolveBlockMoreTarget(
            HomeBlock(1, "本周新片", "", "row", listOf(sampleVod(1, "p", typeId = 16))),
            types = types,
            selectedTypeId = 4,
        )
        assertEquals(4, byTab.typeId)

        val byTitle = resolveBlockMoreTarget(
            HomeBlock(2, "高分动漫", "", "row", listOf(sampleVod(1, "p", typeId = 30), sampleVod(2, "p", typeId = 31))),
            types = types,
            selectedTypeId = 0,
        )
        assertEquals(6, byTitle.typeId)

        val byUniformVodType = resolveBlockMoreTarget(
            HomeBlock(3, "精选专题", "", "row", listOf(sampleVod(1, "p", typeId = 16), sampleVod(2, "p", typeId = 16))),
            types = types,
            selectedTypeId = 0,
        )
        assertEquals(16, byUniformVodType.typeId)
    }

    private fun sampleVod(id: Int, poster: String?, typeId: Int = 0) = Vod(
        id = id,
        name = "vod-$id",
        poster = poster,
        remarks = null,
        year = null,
        area = null,
        score = null,
        blurb = null,
        playSources = emptyList(),
        typeId = typeId,
    )
}

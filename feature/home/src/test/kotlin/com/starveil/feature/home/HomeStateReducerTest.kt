package com.starveil.feature.home

import com.starveil.core.common.AppResult
import com.starveil.core.model.HomeBlock
import com.starveil.core.model.HomeLink
import com.starveil.core.model.HomeSpotlight
import com.starveil.core.model.HomeVariant
import com.starveil.core.model.SkinId
import com.starveil.core.model.Skins
import com.starveil.core.model.StartupConfig
import org.junit.Assert
import org.junit.Test

class HomeStateReducerTest {

    @Test
    fun `withStartup applies skin variant and columns while withDefaultLayout restores fallback`() {
        val initial = HomeDraft.initial(null)
        val updated = initial.withStartup(startupConfig(skin = SkinId.BILIBILI, columns = 2))

        Assert.assertEquals(HomeVariant.CARD_GRID_D, updated.layout.variant)
        Assert.assertEquals(2, updated.layout.columns)

        val fallback = updated.withDefaultLayout()
        Assert.assertEquals(Skins.home(SkinId.DEFAULT), fallback.layout.variant)
        Assert.assertEquals(StartupConfig.DEFAULT_HOME_COLUMNS, fallback.layout.columns)
        Assert.assertFalse(fallback.layout.pushEnabled)
    }

    @Test
    fun `withCategory keeps existing blocks and links when snapshot fields are null`() {
        val existingBlocks = listOf(
            HomeBlock(id = 1, title = "专区", subtitle = "", layout = "row", vods = emptyList()),
        )
        val existingLinks = listOf(
            HomeLink(title = "热榜", subtitle = "", bg = "", targetType = "rank", targetId = 0, url = ""),
        )
        val base = HomeDraft.initial(null).copy(blocks = existingBlocks, links = existingLinks)
        val snapshot = HomeCategoryLoader.Snapshot(
            list = AppResult.Success(emptyList()),
            hot = HomeSpotlight(title = "新热榜"),
            guess = HomeSpotlight(title = "新猜你喜欢"),
            hero = HomeSpotlight(),
            banners = emptyList(),
            blocks = null,
            links = null,
        )

        val next = base.withCategory(snapshot)
        Assert.assertEquals(existingBlocks, next.blocks)
        Assert.assertEquals(existingLinks, next.links)
        Assert.assertEquals("新热榜", next.hot.title)
        Assert.assertEquals("新猜你喜欢", next.guess.title)
    }
}

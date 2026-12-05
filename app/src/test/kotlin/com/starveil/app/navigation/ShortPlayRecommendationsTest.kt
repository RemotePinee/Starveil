package com.starveil.app.navigation

import com.starveil.core.common.ad.AdPlacements
import com.starveil.core.model.SecondTab
import com.starveil.core.model.Session
import com.starveil.core.model.ShortPlayType
import com.starveil.core.model.SkinId
import com.starveil.core.model.SkinResolution
import com.starveil.core.model.StartupConfig
import com.starveil.core.model.Vod
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

/** 短剧相关推荐的分类集合与回落规则：父分类下的子分类（如「现言」）必须被识别。 */
class ShortPlayRecommendationsTest {

    @Test
    fun `recommendation type ids include parent categories, child categories, and tabs`() {
        val startup = StartupConfig(
            skin = SkinResolution(
                skin = SkinId.DEFAULT,
                fromLocalOverride = false,
                contractBroken = false,
                unknownCode = false,
            ),
            bannerStyleCode = null,
            secondTab = SecondTab.TOPIC,
            homeCardColumns = StartupConfig.DEFAULT_HOME_COLUMNS,
            appUiHomeSmallIcons = null,
            topBarUsesBanner = false,
            playRecommendEnabled = true,
            ads = AdPlacements(),
            payments = emptyList(),
            searchHot = emptyList(),
            shortplayTypeId = 30,
            shortplayTypes = listOf(ShortPlayType(id = 40, name = "红果真人剧")),
            shortplayTabs = listOf(ShortPlayType(id = 41, name = "红果漫剧")),
            shortplayCategories = listOf(
                ShortPlayType(
                    id = 40,
                    name = "红果真人剧",
                    children = listOf(
                        ShortPlayType(id = 401, name = "现言"),
                        ShortPlayType(id = 402, name = "武侠"),
                    ),
                ),
            ),
        )

        val ids = shortPlayRecommendationTypeIds(startup)

        assertEquals(setOf(30, 40, 41, 401, 402), ids)
        assertEquals(401, resolveRecommendationTypeId(typeId = 401, configuredIds = ids))
    }

    @Test
    fun `resolveRecommendationTypeId falls back to first configured shortplay id when needed`() {
        assertEquals(40, resolveRecommendationTypeId(typeId = 999, configuredIds = linkedSetOf(40, 401)))
        assertEquals(40, resolveRecommendationTypeId(typeId = 0, configuredIds = linkedSetOf(40, 401)))
        assertEquals(401, resolveRecommendationTypeId(typeId = 401, configuredIds = emptySet()))
        assertNull(resolveRecommendationTypeId(typeId = 0, configuredIds = emptySet()))
    }

    @Test
    fun `cache reuses category items across dramas and excludes current vod`() {
        val cache = ShortPlayRecommendationCache()
        val session = testSession("7")
        val list = listOf(
            testVod(id = 101, name = "短剧A"),
            testVod(id = 102, name = "短剧B"),
            testVod(id = 103, name = "短剧C"),
        )
        cache.put(session, typeId = 401, items = list)

        assertEquals(listOf(102, 103), cache.get(session, typeId = 401, excludeVodId = 101)?.map { it.id })
        assertEquals(listOf(101, 103), cache.get(session, typeId = 401, excludeVodId = 102)?.map { it.id })
        assertNull(cache.get(testSession("8"), typeId = 401, excludeVodId = 101))
    }

    private fun testSession(userId: String) = Session(
        userId = userId,
        userName = "u$userId",
        nickName = "n$userId",
        groupId = "1",
        groupName = "默认",
        userCheck = "chk",
        portrait = "",
    )

    private fun testVod(id: Int, name: String) = Vod(
        id = id,
        name = name,
        poster = null,
        remarks = null,
        year = null,
        area = null,
        score = null,
        blurb = null,
        playSources = emptyList(),
        typeId = 401,
    )
}

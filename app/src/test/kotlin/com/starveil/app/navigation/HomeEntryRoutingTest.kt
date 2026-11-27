package com.starveil.app.navigation

import com.starveil.core.model.VodOrder
import com.starveil.feature.home.HomeMoreTarget
import com.starveil.feature.home.filterRoute
import com.starveil.feature.live.LIVE_ROUTE
import com.starveil.feature.rank.RANK_ROUTE
import com.starveil.feature.shortplay.shortPlayCategoryRoute
import com.starveil.feature.topic.TOPIC_LIST_ROUTE
import com.starveil.feature.user.UserNavigation
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class HomeEntryRoutingTest {

    @Test
    fun `every home module more target routes to its matching destination`() {
        val rankMore = resolveHomeMoreRoute(HomeMoreTarget.Hot(typeId = 0))
        assertEquals(RANK_ROUTE, rankMore.route)
        assertTrue(rankMore.singleTop)

        val categoryHotMore = resolveHomeMoreRoute(HomeMoreTarget.Hot(typeId = 4))
        assertEquals(filterRoute(typeId = 4, order = VodOrder.HITS), categoryHotMore.route)
        assertFalse(categoryHotMore.singleTop)

        val guessMore = resolveHomeMoreRoute(HomeMoreTarget.Guess(typeId = 5))
        assertEquals(filterRoute(typeId = 5, order = VodOrder.SCORE), guessMore.route)

        val featuredMore = resolveHomeMoreRoute(HomeMoreTarget.Featured(typeId = 0))
        assertEquals(filterRoute(typeId = 0, order = VodOrder.SCORE), featuredMore.route)

        val blockMore = resolveHomeMoreRoute(HomeMoreTarget.Block(typeId = 6, title = "动漫"))
        assertEquals(filterRoute(typeId = 6), blockMore.route)

        val shortplayBlock = resolveHomeMoreRoute(
            HomeMoreTarget.Block(typeId = 10, title = "短剧"),
            shortplayIds = setOf(10),
        )
        assertEquals(shortPlayCategoryRoute(10), shortplayBlock.route)

        val topicMore = resolveHomeMoreRoute(HomeMoreTarget.Topic)
        assertEquals(TOPIC_LIST_ROUTE, topicMore.route)
        assertTrue(topicMore.singleTop)

        val liveMore = resolveHomeMoreRoute(HomeMoreTarget.Live)
        assertEquals(LIVE_ROUTE, liveMore.route)
        assertTrue(liveMore.singleTop)

        val continueMore = resolveHomeMoreRoute(HomeMoreTarget.Continue)
        assertEquals(UserNavigation.HISTORY_ROUTE, continueMore.route)
    }
}

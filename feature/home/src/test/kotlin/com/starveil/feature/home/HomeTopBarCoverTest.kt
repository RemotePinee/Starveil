package com.starveil.feature.home

import org.junit.Assert.assertEquals
import org.junit.Test

/**
 * 顶栏落地的判定。
 *
 * 背景：顶栏有"压在轮播剧照上（白字 + 压暗）"和"落在页面底色上（深字）"两态。
 * 没有轮播图时根本没有剧照可压——必须一直坐在页面底色上。
 * 之前的实现只看滚动距离，而滚动距离取的是列表第 0 项的位移，
 * 没轮播时那一项是第一个模块，于是"没轮播滑一下也会走一遍过渡"。
 */
class HomeTopBarCoverTest {

    private val threshold = 48f

    @Test
    fun `no banner always lands the top bar`() {
        // 顶部没滚动、滚到一半、滚到底：三种情况都必须是落地态
        assertEquals(1f, topBarCoverTarget(scrollPx = 0f, thresholdPx = threshold, hasBanner = false))
        assertEquals(1f, topBarCoverTarget(scrollPx = 20f, thresholdPx = threshold, hasBanner = false))
        assertEquals(1f, topBarCoverTarget(scrollPx = 999f, thresholdPx = threshold, hasBanner = false))
    }

    @Test
    fun `with banner the top bar lands only after crossing the threshold`() {
        assertEquals(0f, topBarCoverTarget(scrollPx = 0f, thresholdPx = threshold, hasBanner = true))
        assertEquals(0f, topBarCoverTarget(scrollPx = threshold, thresholdPx = threshold, hasBanner = true))
        assertEquals(1f, topBarCoverTarget(scrollPx = threshold + 1f, thresholdPx = threshold, hasBanner = true))
    }
}

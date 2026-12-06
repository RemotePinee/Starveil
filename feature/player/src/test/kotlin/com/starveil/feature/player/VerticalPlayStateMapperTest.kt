package com.starveil.feature.player

import com.starveil.core.model.ShortPlay
import org.junit.Assert.assertEquals
import org.junit.Test

class VerticalPlayStateMapperTest {

    @Test
    fun `verticalInitialState shows preview blurb immediately and falls back when blank`() {
        val cached = shortPlayVod().copy(blurb = "详情缓存里的简介")
        val withPreviewBlurb = ShortPlay(
            id = VOD_ID,
            title = "炙爱",
            cover = null,
            episodeCount = 77,
            freeEpisodes = 0,
            category = "现言",
            categoryParent = "红果真人剧",
            blurb = "列表首帧简介",
        )
        assertEquals(
            "列表首帧简介",
            verticalInitialState(VOD_ID, withPreviewBlurb, cached).description,
        )

        val blankPreviewBlurb = withPreviewBlurb.copy(blurb = "   ")
        assertEquals(
            "详情缓存里的简介",
            verticalInitialState(VOD_ID, blankPreviewBlurb, cached).description,
        )
    }
}

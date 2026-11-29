package com.starveil.feature.detail

import com.starveil.core.model.PlaySource
import com.starveil.core.model.PlayUrl
import com.starveil.core.model.PlayerInfo
import org.junit.Assert.assertEquals
import org.junit.Test

/** 合并后不同来源可能给出同一个显示名；撞名必须补出可区分的标签。 */
class DetailSourceTabLabelsTest {

    @Test
    fun `unique names stay as they are`() {
        val labels = sourceTabLabels(listOf(line(0, "高清", "hema"), line(1, "备用", "ncat")))

        assertEquals(listOf("高清", "备用"), labels)
    }

    @Test
    fun `duplicate names are disambiguated by line code`() {
        val labels = sourceTabLabels(listOf(line(0, "高清", "hema"), line(1, "高清", "ncat")))

        assertEquals(listOf("高清·hema", "高清·ncat"), labels)
    }

    @Test
    fun `duplicate names without code fall back to position`() {
        val labels = sourceTabLabels(listOf(line(2, "默认", ""), line(5, "默认", "")))

        assertEquals(listOf("默认·线路 1", "默认·线路 2"), labels)
    }

    private fun line(index: Int, name: String, code: String): PlaySource = PlaySource(
        index = index,
        name = name,
        episodes = listOf(PlayUrl(episodeNumber = 1, title = "第1集", url = "u")),
        playerInfo = PlayerInfo(
            parseTargets = emptyList(),
            directLinkPatterns = emptyList(),
            headerPatterns = emptyList(),
            headers = emptyMap(),
        ),
        code = code,
    )
}

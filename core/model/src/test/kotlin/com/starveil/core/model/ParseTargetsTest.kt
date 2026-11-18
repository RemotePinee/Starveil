package com.starveil.core.model

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * 解析入口的选择顺序：App 优先 JSON、Web 优先网页（Web 端在服务端算）。
 *
 * 这里钉住三件事：JSON 排最前、网页型排第二、全站 parse2 只作兜底；
 * 空串与重复项在构造时就去掉，失败计数才不会被无效目标占掉。
 */
class ParseTargetsTest {

    private fun source(
        parseUrl: String = "",
        parseJsonUrl: String = "",
        fallback: List<String> = emptyList(),
    ) = PlaySource(
        index = 0,
        name = "测试线路",
        episodes = emptyList(),
        playerInfo = PlayerInfo(
            parseTargets = fallback,
            directLinkPatterns = emptyList(),
            headerPatterns = emptyList(),
            headers = emptyMap(),
        ),
        needParse = true,
        parseUrl = parseUrl,
        parseJsonUrl = parseJsonUrl,
    )

    @Test
    fun `json interface comes first and is typed`() {
        val targets = source(
            parseUrl = "https://web.example.com/?url=",
            parseJsonUrl = "https://api.example.com/jx.php?url=",
        ).parseTargets()

        assertEquals(2, targets.size)
        assertEquals("https://api.example.com/jx.php?url=", targets[0].url)
        assertTrue("显式 JSON 接口必须带 json 标记，不靠 URL 猜", targets[0].json)
        assertEquals("https://web.example.com/?url=", targets[1].url)
        assertEquals(false, targets[1].json)
    }

    @Test
    fun `web interface is followed by the global fallback list`() {
        val targets = source(
            parseUrl = "https://web.example.com/?url=",
            fallback = listOf("https://jx.example.com/json.php?url=", " "),
        ).parseTargets()

        assertEquals(
            listOf("https://web.example.com/?url=", "https://jx.example.com/json.php?url="),
            targets.map { it.url },
        )
        // 全站列表里的类型仍按 URL 标记判断（老数据没有显式类型）
        assertTrue(targets[1].json)
    }

    @Test
    fun `duplicates are collapsed`() {
        val same = "https://jx.example.com/?url="
        val targets = source(parseUrl = same, fallback = listOf(same)).parseTargets()
        assertEquals(listOf(same), targets.map { it.url })
    }
}

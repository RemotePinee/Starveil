package com.starveil.feature.assistant

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** 验证助手流式回答的 Markdown 块切分规则。 */
class AssistantMarkdownTest {

    @Test
    fun `parses headings tables lists quotes and fenced code`() {
        val md = listOf(
            "## 今日推荐",
            "",
            "| 片名 | 年份 | 亮点 |",
            "|---|---|---|",
            "| 《繁花》 | 2023 | 群像剧 |",
            "",
            "- **节奏稳**：群像扎实",
            "- 支持 `4K` 播放",
            "",
            "> 如片库暂无，可点求片收录。",
            "",
            "```",
            "vod_id=7",
            "```",
        ).joinToString("\n")

        val blocks = parseMarkdownBlocks(md)
        assertEquals(5, blocks.size)
        assertTrue(blocks[0] is MdBlock.Heading)
        assertTrue(blocks[1] is MdBlock.Table)
        assertTrue(blocks[2] is MdBlock.BulletList)
        assertTrue(blocks[3] is MdBlock.Quote)
        assertTrue(blocks[4] is MdBlock.Code)

        val table = blocks[1] as MdBlock.Table
        assertEquals(listOf("片名", "年份", "亮点"), table.headers)
        assertEquals(1, table.rows.size)
        assertEquals("《繁花》", table.rows[0][0])
    }
}

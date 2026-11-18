package com.starveil.core.network

import com.starveil.core.network.mapper.toDomain
import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Test

/**
 * 榜单条目必须带上真实热度（`vod_hits` = 时间窗内播放次数）。
 *
 * 之前 DTO 声明里根本没有这个字段：服务端算了热度，客户端一律丢掉，
 * 榜单行只能拿备注/评分凑文案，最后落到「暂无热度数据」。
 */
class RankHitsContractTest {

    private val json = Json { ignoreUnknownKeys = true }

    @Test
    fun `rank row keeps the window play count`() {
        val body = """
            {"code":200,"msg":"ok","data":{"list":[
              {"vod_id":313,"vod_name":"荣誉至上","vod_remarks":"","vod_score":"","vod_hits":5},
              {"vod_id":314,"vod_name":"警察轶事","vod_remarks":"","vod_score":"","vod_hits":2}
            ]}}
        """.trimIndent()

        val board = json.decodeFromString<
            com.starveil.core.network.dto.ApiEnvelopeDto<com.starveil.core.network.dto.RankBoardDto>,
            >(body)

        val vods = requireNotNull(board.data).toDomain()

        assertEquals(listOf(5, 2), vods.map { it.hits })
    }
}

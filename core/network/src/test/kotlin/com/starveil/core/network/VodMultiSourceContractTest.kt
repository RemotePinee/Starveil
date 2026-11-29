package com.starveil.core.network

import com.starveil.core.model.defaultSourceIndex
import com.starveil.core.model.lineSources
import com.starveil.core.network.mapper.toDomain
import kotlinx.coroutines.test.runTest
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

/**
 * 多源同剧合并后的详情契约。
 *
 * 与 `VodContractTest` 分开：那边是单线路详情/列表的主契约，这里只验证
 * 多线路、退役线与旧字段缺失——合并后服务端会把同剧的多个来源并进一个 `vod_play_list`。
 */
class VodMultiSourceContractTest {

    private lateinit var server: MockWebServer
    private lateinit var api: StarveilApi

    @Before
    fun setUp() {
        server = MockWebServer()
        server.start()
        val client = ApiClient(
            host = server.url("/").toString(),
            signature = ApiSignature(secret = "test-secret"),
        )
        api = client.api
    }

    @After
    fun tearDown() {
        server.shutdown()
    }

    @Test
    fun `multi-source play list keeps backend order and sid independent from index`() = runTest {
        // 合并后 sid 按升序追加，未必与下标同值；详情页按下标选中，
        // 弹幕/试看按 sid 定位，映射层必须两个都保留
        server.enqueue(
            jsonResponse(
                """{"code":200,"msg":"ok","data":{"vod_id":101,"vod_name":"测试影片",""" +
                    """"vod_play_list":[""" +
                    """{"sid":1,"from":"a","urls":[{"nid":1,"name":"第1集","url":"a-1"}]},""" +
                    """{"sid":5,"from":"b","urls":[{"nid":1,"name":"第1集","url":"b-1"}]},""" +
                    """{"sid":9,"from":"c","urls":[{"nid":1,"name":"第1集","url":"c-1"}]}]}}""",
            ),
        )

        val vod = requireNotNull(api.vodDetail(vodId = 101).data).toDomain()

        assertEquals(listOf(0, 1, 2), vod.playSources.map { it.index })
        assertEquals(listOf(1, 5, 9), vod.playSources.map { it.sid })
        assertEquals(listOf("a", "b", "c"), vod.playSources.map { it.code })
    }

    @Test
    fun `retired line with empty urls decodes and is skipped by source selection`() = runTest {
        server.enqueue(
            jsonResponse(
                """{"code":200,"msg":"ok","data":{"vod_id":101,"vod_name":"测试影片",""" +
                    """"vod_play_list":[""" +
                    """{"sid":0,"from":"a","urls":[{"nid":1,"name":"第1集","url":"a-1"}]},""" +
                    """{"sid":1,"from":"retired","urls":[]},""" +
                    """{"sid":2,"from":"c","urls":[{"nid":1,"name":"第1集","url":"c-1"}]}]}}""",
            ),
        )

        val vod = requireNotNull(api.vodDetail(vodId = 101).data).toDomain()

        // 退役线路保留行但剧集为空：解析不能失败，选源必须跳过它
        assertEquals(3, vod.playSources.size)
        assertTrue(vod.playSources[1].episodes.isEmpty())
        assertEquals(listOf(0, 2), vod.lineSources().map { it.index })
        assertEquals(0, vod.defaultSourceIndex())
    }

    @Test
    fun `detail without sid decodes to zero for old backends and snapshots`() = runTest {
        // 老后端/旧快照没有 sid 字段：默认 0，不能因此整份详情解析失败（快照不 bump）
        server.enqueue(
            jsonResponse(
                """{"code":200,"msg":"ok","data":{"vod_id":101,"vod_name":"测试影片",""" +
                    """"vod_play_list":[{"from":"hema","urls":[{"nid":1,"name":"第1集","url":"a-1"}]}]}}""",
            ),
        )

        val vod = requireNotNull(api.vodDetail(vodId = 101).data).toDomain()

        assertEquals(0, vod.playSources.single().sid)
        assertEquals(0, vod.playSources.single().index)
    }

    private fun jsonResponse(body: String): MockResponse = MockResponse()
        .setResponseCode(200)
        .setHeader("Content-Type", "application/json; charset=utf-8")
        .setBody(body)
}

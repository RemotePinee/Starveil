package com.starveil.core.data

import com.starveil.core.common.AppError
import com.starveil.core.common.AppResult
import com.starveil.core.model.Danmu
import com.starveil.core.model.DanmuTarget
import com.starveil.core.network.dto.ApiEnvelopeDto
import com.starveil.core.network.dto.DanmuItemDto
import com.starveil.core.network.dto.DanmuListDataDto
import java.io.IOException
import kotlinx.coroutines.test.runTest
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.ResponseBody.Companion.toResponseBody
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import retrofit2.HttpException
import retrofit2.Response

/**
 * 弹幕仓库：对接 `v1.danmu`（keyset 分页）与 `v1.danmu/add`。
 *
 * 重点守六件事：
 * 1. 三个坐标原样透传（`vod_id` / `sid` / `nid`）；
 * 2. 游标是上一页最后一条的 `(danmaku_time, danmaku_id)`，不是 page；
 * 3. 服务端的秒要换成毫秒，`danmaku_type` 与发送表单的 `type` 都要带上；
 * 4. `code == 200` 才成功，401 要保留成 `AppError.Http` 让播放页去弹登录；
 * 5. 发送必须带 `client_msg_id`，否则服务端没法去重；
 * 6. `pending` 折算成 `status = 0`（待审），颜色原样透传、不补井号。
 */
class DefaultDanmuRepositoryTest {

    @Test
    fun `list maps seconds to millis and keeps the target`() = runTest {
        val api = FakeDanmuApi {
            DanmuListDataDto(
                total = 1,
                list = listOf(
                    DanmuItemDto(
                        id = 7001,
                        time = 12.5,
                        type = 1,
                        color = "#FFFFFF",
                        text = "名场面",
                        sendTime = 1_763_318_400L,
                    ),
                ),
            )
        }

        val danmu = (DefaultDanmuRepository(api).list(TARGET) as AppResult.Success).value.single()

        assertEquals(12_500L, danmu.atTimeMs)
        assertEquals(1, danmu.type)
        assertEquals("#FFFFFF", danmu.color)
        assertEquals(1_763_318_400L, danmu.createdAt)
        // 首屏游标固定 (0, 0)，limit 用仓库自己的页大小
        val call = api.calls.single()
        assertEquals(7, call.vodId)
        assertEquals(2, call.sid)
        assertEquals(3, call.nid)
        assertEquals(DANMU_PAGE_LIMIT, call.limit)
        assertEquals(0.0, call.afterTime, 0.0)
        assertEquals(0, call.afterId)
    }

    @Test
    fun `empty page is an empty list and not a failure`() = runTest {
        val api = FakeDanmuApi()

        val result = DefaultDanmuRepository(api).list(TARGET)

        assertTrue((result as AppResult.Success).value.isEmpty())
        assertEquals(1, api.calls.size)
    }

    @Test
    fun `keyset cursor follows the last row of each page`() = runTest {
        val first = rows(DANMU_PAGE_LIMIT)
        val second = rows(count = 50, firstId = 201, firstTime = 200.0)
        val api = FakeDanmuApi { call ->
            if (call.afterId == 0) {
                DanmuListDataDto(total = 250, list = first)
            } else {
                DanmuListDataDto(total = 250, list = second)
            }
        }

        val danmu = (DefaultDanmuRepository(api).list(TARGET) as AppResult.Success).value

        assertEquals(250, danmu.size)
        assertEquals(2, api.calls.size)
        // 第二页的游标 = 第一页最后一条：(time=199.0, id=200)
        assertEquals(199.0, api.calls[1].afterTime, 0.0)
        assertEquals(200, api.calls[1].afterId)
        assertEquals(125_000L, danmu[125].atTimeMs)
    }

    @Test
    fun `total stops before asking for another page`() = runTest {
        val api = FakeDanmuApi { DanmuListDataDto(total = DANMU_PAGE_LIMIT, list = rows(DANMU_PAGE_LIMIT)) }

        val danmu = (DefaultDanmuRepository(api).list(TARGET) as AppResult.Success).value

        // 满页且已取满 total：提前收手，不再发一次必然为空的请求
        assertEquals(1, api.calls.size)
        assertEquals(DANMU_PAGE_LIMIT, danmu.size)
    }

    @Test
    fun `max pages caps a server that always returns a full page`() = runTest {
        // 游标一直在前进、total 又是 0：没有页数上限就是死循环
        val api = FakeDanmuApi { call ->
            DanmuListDataDto(
                total = 0,
                list = rows(DANMU_PAGE_LIMIT, firstId = call.afterId + 1, firstTime = call.afterTime + 1.0),
            )
        }

        val danmu = (DefaultDanmuRepository(api).list(TARGET) as AppResult.Success).value

        assertEquals(DANMU_MAX_PAGES, api.calls.size)
        assertEquals(DANMU_MAX_PAGES * DANMU_PAGE_LIMIT, danmu.size)
    }

    @Test
    fun `transport failures are classified and 401 stays an http error`() = runTest {
        // 401 必须是 Http：播放页靠它弹登录层，折成业务码就只剩一句"服务异常"
        val unauthorized = FakeDanmuApi { throw HttpException(Response.error<Any>(401, UNAUTHORIZED_BODY)) }
        val httpError = (DefaultDanmuRepository(unauthorized).list(TARGET) as AppResult.Failure).error
        assertEquals(401, (httpError as AppError.Http).code)

        val offline = FakeDanmuApi { throw IOException("timeout") }
        val networkError = (DefaultDanmuRepository(offline).list(TARGET) as AppResult.Failure).error
        assertTrue(networkError is AppError.Network)
    }

    @Test
    fun `send posts the contract form with an idempotency key`() = runTest {
        val api = FakeDanmuApi()

        val result = DefaultDanmuRepository(api).send(TARGET, "你好", atTimeMs = 12_500, colorHex = HEX_COLOR)

        assertTrue(result is AppResult.Success)
        val fields = api.sends.single()
        assertEquals("7", fields["vod_id"])
        assertEquals("2", fields["sid"])
        assertEquals("3", fields["nid"])
        assertEquals("你好", fields["text"])
        // 颜色原样透传：仓库层补井号的归一已经删掉，兜底只留在渲染层的 parseArgbHexOrNull
        assertEquals(HEX_COLOR, fields["color"])
        // 毫秒换秒，三位小数
        assertEquals("12.500", fields["at"])
        // 不带 type 时默认滚动画，老调用点也拿到 0
        assertEquals("0", fields["type"])
        // 幂等键必须每次都有值，服务端靠它挡弱网重发与连点
        assertTrue(fields.getValue("client_msg_id").isNotBlank())
    }

    @Test
    fun `send business failure keeps the server message`() = runTest {
        val api = FakeDanmuApi().apply {
            sendResponse = ApiEnvelopeDto(code = TOO_FAST_CODE, msg = "发送太频繁")
        }

        val result = DefaultDanmuRepository(api).send(TARGET, "你好", atTimeMs = 0L, colorHex = HEX_COLOR)

        assertEquals(AppError.Business(TOO_FAST_CODE, "发送太频繁"), (result as AppResult.Failure).error)
    }

    @Test
    fun `pending rows map to an unapproved status`() = runTest {
        val api = FakeDanmuApi {
            DanmuListDataDto(
                total = 2,
                list = listOf(
                    DanmuItemDto(id = 1, time = 1.5, text = "已过审", userName = "小王"),
                    DanmuItemDto(id = 2, time = 2.5, text = "待审", pending = true),
                ),
            )
        }

        val danmu = (DefaultDanmuRepository(api).list(TARGET) as AppResult.Success).value

        assertEquals(1_500L, danmu[0].atTimeMs)
        assertEquals(Danmu.STATUS_APPROVED, danmu[0].status)
        assertEquals("小王", danmu[0].userName)
        assertEquals(Danmu.STATUS_PENDING, danmu[1].status)
        // 服务端没给昵称就留 null：空串会被当成一个空名字画到弹幕旁边
        assertNull(danmu[1].userName)
        // 作者 id 服务端不下发，恒为 0 仅占位
        assertEquals(0, danmu[1].userId)
    }

    @Test
    fun `send keeps the display type and the seconds to millis round trip`() = runTest {
        val api = FakeDanmuApi {
            // 小数秒：列表方向也要精确落到毫秒，不能靠"最多差一毫秒"糊过去
            DanmuListDataDto(total = 1, list = listOf(DanmuItemDto(id = 1, time = 12.345, text = "小数秒")))
        }

        val repository = DefaultDanmuRepository(api)
        val danmu = (repository.list(TARGET) as AppResult.Success).value.single()
        repository.send(TARGET, "置顶", atTimeMs = danmu.atTimeMs, colorHex = HEX_COLOR, type = TYPE_TOP)

        val fields = api.sends.single()
        assertEquals(12_345L, danmu.atTimeMs)
        // 同一个换算函数：列表的秒 → 毫秒，发送的毫秒 → 秒，往返结果一致
        assertEquals("12.345", fields["at"])
        // 1 = 顶部：服务端按 type 决定这条固定在上方还是滚动
        assertEquals(TYPE_TOP.toString(), fields["type"])
    }
}

/** 一次列表请求的参数；断言游标序列时按它比对。 */
private data class ListCall(
    val vodId: Int,
    val sid: Int,
    val nid: Int,
    val limit: Int,
    val afterTime: Double,
    val afterId: Int,
)

/** 只实现弹幕两条方法的替身：其余接口由 [StubStarveilApi] 统一抛"not used"。 */
private class FakeDanmuApi(
    /** 按请求参数回一页；需要模拟传输失败时直接抛异常。 */
    private val respond: (ListCall) -> DanmuListDataDto = { DanmuListDataDto() },
) : StubStarveilApi() {

    val calls = mutableListOf<ListCall>()
    val sends = mutableListOf<Map<String, String>>()
    var sendResponse: ApiEnvelopeDto<Unit> = ApiEnvelopeDto(code = 200, msg = "ok")

    override suspend fun danmuList(
        vodId: Int,
        sid: Int,
        nid: Int,
        limit: Int,
        afterTime: Double,
        afterId: Int,
    ): ApiEnvelopeDto<DanmuListDataDto> {
        val call = ListCall(vodId, sid, nid, limit, afterTime, afterId)
        calls += call
        return ApiEnvelopeDto(code = 200, msg = "ok", data = respond(call))
    }

    override suspend fun danmuSend(fields: Map<String, String>): ApiEnvelopeDto<Unit> {
        sends += fields
        return sendResponse
    }
}

/** 造一页弹幕：id 与时间都从 [firstId] / [firstTime] 起逐条递增，游标才有前进的空间。 */
private fun rows(count: Int, firstId: Int = 1, firstTime: Double = 0.0): List<DanmuItemDto> =
    List(count) { index ->
        DanmuItemDto(id = firstId + index, time = firstTime + index, text = "弹幕${firstId + index}")
    }

private val TARGET = DanmuTarget(vodId = 7, sid = 2, nid = 3)

/**
 * 弹幕颜色常量放这里：颜色字面量只允许出现在 designsystem 令牌里，测试里用变量拼。
 *
 * 带井号是因为合法性由面板的选择器保证：仓库原样透传，不再补 `#`。
 */
private const val HEX_COLOR = "#FF7F00"

/** 展示方式：1 = 顶部（与服务端 `danmaku_type` 同值，见 `DanmuItem.TYPE_TOP`）。 */
private const val TYPE_TOP = 1

/** 服务端频控的业务码：HTTP 429 的道理相同，这里走"HTTP 200 + 非 200 业务码"那条分支。 */
private const val TOO_FAST_CODE = 1003

private val UNAUTHORIZED_BODY = """{"code":401,"msg":"请先登录"}"""
    .toResponseBody("application/json".toMediaType())

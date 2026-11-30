package com.starveil.core.data

import androidx.datastore.preferences.core.PreferenceDataStoreFactory
import com.starveil.core.network.ClientEventApi
import java.io.File
import java.nio.file.Files
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.UnconfinedTestDispatcher
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.runTest
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.ResponseBody.Companion.toResponseBody
import org.junit.Assert.assertEquals
import org.junit.Test
import retrofit2.Response

/**
 * 埋点离线队列：成功出队、429/5xx 留队、毒丸 4xx 丢弃、队列封顶。
 *
 * DataStore 用临时文件 + 测试调度器：不碰真实应用目录，读写也是确定性的。
 */
@OptIn(ExperimentalCoroutinesApi::class)
class ClientEventRepositoryTest {

    @Test
    fun `successful report carries the assistant card fields`() = runTest {
        withRepository { repo, api ->
            repo.reportVodCardClick(vodId = 952, target = "play", positionIndex = 2)
            advanceUntilIdle()

            assertEquals(1, api.calls.size)
            assertEquals(
                mapOf(
                    "event" to "vod_card_click",
                    "vod_id" to "952",
                    "target" to "play",
                    "position" to "assistant:2",
                    "platform" to "android",
                ),
                api.calls.single(),
            )
        }
    }

    @Test
    fun `429 keeps the event for the next flush`() = runTest {
        withRepository { repo, api ->
            api.code = 429
            repo.reportVodCardClick(vodId = 952, target = "play", positionIndex = 1)
            advanceUntilIdle()
            assertEquals(1, api.calls.size)

            api.code = 204
            repo.flush()
            advanceUntilIdle()

            // 同一条事件被重试一次，没有丢
            assertEquals(2, api.calls.size)
            assertEquals(api.calls[0], api.calls[1])
        }
    }

    @Test
    fun `permanent 4xx drops the event instead of blocking the queue`() = runTest {
        withRepository { repo, api ->
            api.code = 400
            repo.reportVodCardClick(vodId = 952, target = "play", positionIndex = 1)
            advanceUntilIdle()

            api.code = 204
            repo.flush()
            advanceUntilIdle()

            // 400 是本条事件非法：丢弃，不再重试
            assertEquals(1, api.calls.size)
        }
    }

    @Test
    fun `queue keeps only the newest 50 events`() = runTest {
        withRepository { repo, api ->
            api.code = 429
            repeat(60) { index ->
                repo.reportVodCardClick(vodId = 100 + index, target = "play", positionIndex = index + 1)
            }
            advanceUntilIdle()
            val failedCalls = api.calls.size

            api.code = 204
            repo.flush()
            advanceUntilIdle()

            // 前 10 条被挤掉，重放的是 index 10..59 这 50 条
            val replayed = api.calls.drop(failedCalls)
            assertEquals(50, replayed.size)
            assertEquals("110", replayed.first()["vod_id"])
            assertEquals("11", replayed.first()["position"].orEmpty().substringAfter(':'))
            assertEquals("159", replayed.last()["vod_id"])
        }
    }

    @Test
    fun `invalid ids are ignored`() = runTest {
        withRepository { repo, api ->
            repo.reportVodCardClick(vodId = 0, target = "play", positionIndex = 1)
            repo.reportVodCardClick(vodId = 952, target = "play", positionIndex = 0)
            advanceUntilIdle()

            assertEquals(0, api.calls.size)
        }
    }

    /** 建一套临时 DataStore + 假接口；测试结束取消 DataStore 作用域并删目录。 */
    private suspend fun TestScope.withRepository(
        block: suspend TestScope.(DefaultClientEventRepository, FakeClientEventApi) -> Unit,
    ) {
        val dir = Files.createTempDirectory("client-event").toFile()
        val storeScope = CoroutineScope(SupervisorJob() + UnconfinedTestDispatcher(testScheduler))
        val dataStore = PreferenceDataStoreFactory.create(
            scope = storeScope,
            produceFile = { File(dir, "client_event.preferences_pb") },
        )
        val api = FakeClientEventApi()
        val repo = DefaultClientEventRepository(
            api = api,
            dataStore = dataStore,
            scope = this,
            ioDispatcher = UnconfinedTestDispatcher(testScheduler),
        )
        try {
            block(repo, api)
        } finally {
            storeScope.cancel()
            dir.deleteRecursively()
        }
    }
}

private class FakeClientEventApi : ClientEventApi {

    var code: Int = 204

    val calls = mutableListOf<Map<String, String>>()

    override suspend fun report(fields: Map<String, String>): Response<Unit> {
        calls += fields
        return if (code in SUCCESS_RANGE) {
            Response.success(code, Unit)
        } else {
            Response.error(code, "".toResponseBody(PLAIN_TEXT))
        }
    }

    private companion object {
        val SUCCESS_RANGE = 200..299
        val PLAIN_TEXT = "text/plain".toMediaType()
    }
}

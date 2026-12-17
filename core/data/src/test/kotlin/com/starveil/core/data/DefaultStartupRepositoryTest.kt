package com.starveil.core.data

import com.starveil.core.common.AppError
import com.starveil.core.common.AppResult
import com.starveil.core.model.SkinId
import com.starveil.core.network.dto.ApiEnvelopeDto
import com.starveil.core.network.dto.StartupDto
import java.io.IOException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.JsonPrimitive
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * 启动配置仓库测试：守住 5 分钟 TTL、前后台 [DefaultStartupRepository.invalidate]、
 * `updates` 响应式广播、单飞合并，以及 AGENTS.md 第 9 节「失败分支绝不覆盖已有好数据」。
 */
class DefaultStartupRepositoryTest {

    @Test
    fun `load caches within ttl and reapplies local theme override without extra request`() = runTest {
        var now = 10_000L
        val api = FakeStartupApi(
            responses = ArrayDeque(listOf(successEnvelope(themeUi = "1", forceLogin = 1))),
        )
        val repo = DefaultStartupRepository(api = api, nowMs = { now })

        assertNull(repo.cached())
        assertNull(repo.updates.value)

        val first = (repo.load() as AppResult.Success).value
        assertEquals(1, api.calls)
        assertEquals(SkinId.YOUKU, first.skin.skin)
        assertTrue(first.forceLogin)
        assertEquals(first, repo.cached())
        assertEquals(first, repo.updates.value)

        // 4 分 59 秒内命中进程内缓存，并按调用方传入的本地皮肤覆写映射
        now += 4L * 60 * 1000 + 59_000L
        val overridden = (repo.load(localThemeOverride = "3") as AppResult.Success).value
        assertEquals(1, api.calls)
        assertEquals(SkinId.BILIBILI, overridden.skin.skin)
        assertTrue(overridden.skin.fromLocalOverride)
        assertEquals(SkinId.YOUKU, repo.cached()?.skin?.skin)
    }

    @Test
    fun `ttl expiry and clock rollback both force a network refresh and broadcast updates`() = runTest {
        var now = 100_000L
        val api = FakeStartupApi(
            responses = ArrayDeque(
                listOf(
                    successEnvelope(themeUi = "1", forceLogin = 1),
                    successEnvelope(themeUi = "2", forceLogin = 0),
                    successEnvelope(themeUi = "3", forceLogin = 1),
                ),
            ),
        )
        val repo = DefaultStartupRepository(api = api, nowMs = { now })

        repo.load()
        assertEquals(1, api.calls)

        // 超过 5 分钟 TTL 后必须回源，并把新配置推到 updates
        now += 5L * 60 * 1000
        val refreshed = (repo.load() as AppResult.Success).value
        assertEquals(2, api.calls)
        assertFalse(refreshed.forceLogin)
        assertEquals(SkinId.KATONG, refreshed.skin.skin)
        assertEquals(refreshed, repo.updates.value)

        // 系统时钟回拨按已过期处理，宁可多一次请求
        now -= 1_000L
        val afterRollback = (repo.load() as AppResult.Success).value
        assertEquals(3, api.calls)
        assertTrue(afterRollback.forceLogin)
        assertEquals(SkinId.BILIBILI, afterRollback.skin.skin)
        assertEquals(afterRollback, repo.updates.value)
    }

    @Test
    fun `invalidate keeps cached snapshot and updates while forcing next load to refetch`() = runTest {
        var now = 50_000L
        val api = FakeStartupApi(
            responses = ArrayDeque(
                listOf(
                    successEnvelope(themeUi = "1", forceLogin = 1),
                    successEnvelope(themeUi = "4", forceLogin = 0),
                ),
            ),
        )
        val repo = DefaultStartupRepository(api = api, nowMs = { now })

        val initial = (repo.load() as AppResult.Success).value
        repo.invalidate()

        // 失效只清 TTL 时间戳，首帧缓存和 updates 均保留旧配置
        assertEquals(initial, repo.cached())
        assertEquals(initial, repo.updates.value)

        val updated = (repo.load() as AppResult.Success).value
        assertEquals(2, api.calls)
        assertFalse(updated.forceLogin)
        assertEquals(SkinId.BILIBILI2, updated.skin.skin)
        assertEquals(updated, repo.cached())
        assertEquals(updated, repo.updates.value)
    }

    @Test
    fun `network or business failure after invalidate never overwrites good cached config`() = runTest {
        val now = 50_000L
        val api = FakeStartupApi(
            responses = ArrayDeque(
                listOf(
                    successEnvelope(themeUi = "2", forceLogin = 1, homeData = "2"),
                    ApiEnvelopeDto(code = 500, msg = "维护中", data = null),
                ),
            ),
        )
        val repo = DefaultStartupRepository(api = api, nowMs = { now })

        val good = (repo.load() as AppResult.Success).value
        repo.invalidate()

        // 业务错误失败分支：不得清空或覆盖已有好数据
        val businessFail = repo.load()
        assertTrue((businessFail as AppResult.Failure).error is AppError.Business)
        assertEquals(good, repo.cached())
        assertEquals(good, repo.updates.value)

        // 网络异常失败分支：同样不得覆盖已有好数据
        api.nextFailure = IOException("offline")
        val networkFail = repo.load()
        assertTrue((networkFail as AppResult.Failure).error is AppError.Network)
        assertNotNull(repo.cached())
        assertEquals(good, repo.cached())
        assertEquals(good, repo.updates.value)
    }

    @Test
    fun `concurrent loads coalesce into a single network request`() = runTest {
        val gate = CompletableDeferred<Unit>()
        val api = FakeStartupApi(
            responses = ArrayDeque(listOf(successEnvelope(themeUi = "1", forceLogin = 0))),
            gate = gate,
        )
        val repo = DefaultStartupRepository(api = api, nowMs = { 10_000L })

        val jobs = List(3) { async { repo.load() } }
        gate.complete(Unit)
        val results = jobs.awaitAll()

        assertEquals(1, api.calls)
        assertTrue(results.all { it is AppResult.Success })
    }
}

private fun successEnvelope(
    themeUi: String,
    forceLogin: Int,
    homeData: String = "3",
): ApiEnvelopeDto<StartupDto> = ApiEnvelopeDto(
    code = 200,
    msg = "ok",
    data = StartupDto(
        themeUi = themeUi,
        forceLogin = JsonPrimitive(forceLogin),
        homeData = homeData,
    ),
)

private class FakeStartupApi(
    private val responses: ArrayDeque<ApiEnvelopeDto<StartupDto>>,
    private val gate: CompletableDeferred<Unit>? = null,
) : StubStarveilApi() {

    var calls: Int = 0
        private set

    var nextFailure: Exception? = null

    override suspend fun startup(): ApiEnvelopeDto<StartupDto> {
        calls++
        gate?.await()
        nextFailure?.let {
            nextFailure = null
            throw it
        }
        return responses.removeFirst()
    }
}

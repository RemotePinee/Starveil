package com.starveil.feature.player

import com.starveil.core.model.PlaybackPhase
import com.starveil.core.model.TrySeeAccess
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.runTest
import org.junit.Test
import org.junit.Assert.assertTrue

/**
 * 付费墙的兜底闸门。
 *
 * 单独成类而不是塞进 `PlayerViewModelTest`：那边已经贴着 detekt 的 LargeClass 上限，
 * 而这条逻辑与"按账号算权限"的主路径是两回事——它防的是**内容侧**（服务端把 url 置空），
 * 两者失败时的表现不同，混在一个类里以后不好定位。
 */
@OptIn(ExperimentalCoroutinesApi::class)
class PlayerPaywallTest {

    @Test
    fun `locked episode without url blocks even when access reports free`() = runTest {
        // trySee 接口失败、未登录、或客户端拿的是付费墙打开前的旧详情时，access 会回 FREE，
        // 而服务端已经把这一集的 url 置空。只信 access 的话空地址会进引擎，
        // 用户看到的是"解析失败"而不是解锁面板。
        val probe = ScriptedProbe(mapOf(0 to listOf("https://cdn.example.com/a.m3u8")))
        val viewModel = playerViewModel(
            probe,
            access = TrySeeAccess.FREE,
            firstEpisodeUrl = "",
            firstEpisodeLocked = true,
        )

        viewModel.start()
        advanceUntilIdle()

        assertTrue(viewModel.state.value.phase is PlaybackPhase.Blocked)
        assertTrue("空地址不应进探测", probe.calls.isEmpty())
    }

    @Test
    fun `unlocked episode with url still plays`() = runTest {
        // 对照组：locked=false 且地址非空时不能被兜底逻辑误伤
        val url = "https://cdn.example.com/a.m3u8"
        val probe = ScriptedProbe(mapOf(0 to listOf(url)))
        val viewModel = playerViewModel(probe, access = TrySeeAccess.FREE, firstEpisodeUrl = url)

        viewModel.start()
        advanceUntilIdle()

        assertTrue(viewModel.state.value.phase is PlaybackPhase.Playing)
    }
}

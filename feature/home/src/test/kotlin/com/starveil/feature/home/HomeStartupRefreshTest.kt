package com.starveil.feature.home

import com.starveil.core.common.AppError
import com.starveil.core.common.AppResult
import com.starveil.core.data.LivePage
import com.starveil.core.data.StartupRepository
import com.starveil.core.model.HomeModule
import com.starveil.core.model.HomeVariant
import com.starveil.core.model.LiveChannel
import com.starveil.core.model.SkinId
import com.starveil.core.model.StartupConfig
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test

/**
 * 首页对启动配置热更新与刷新失败保底的行为校验：
 * - 前后台切回静默刷新推来新配置时，首页原地更新列数、版式与模块，并补拉新开启的模块数据；
 * - 下拉刷新时若启动配置回源失败，必须保留上一次好布局（AGENTS.md 第 9 节），不回退默认布局。
 */
class HomeStartupRefreshTest {

    @get:Rule
    val dispatcherRule = MainDispatcherRule()

    @Test
    fun `startup updates stream refreshes layout and fetches newly enabled modules in place`() {
        val startupRepo = ReactiveFakeStartupRepository(
            startupConfig(
                skin = SkinId.DEFAULT,
                columns = 3,
                modules = listOf(HomeModule.BANNER, HomeModule.HOT),
                pushEnabled = false,
            ),
        )
        val viewModel = HomeViewModel(
            repository = FakeVodRepository(AppResult.Success(listOf(vod())), pushResult = AppResult.Success(4)),
            startupRepository = startupRepo,
            continueWatchingRepository = FakeContinueWatchingRepository(),
            liveRepository = FakeLiveRepository(singleLivePage(id = 9L, name = "新开直播")),
        )

        val before = viewModel.state.value as HomeUiState.Content
        assertEquals(3, before.columns)
        assertTrue(before.lives.isEmpty())
        assertEquals(0, before.pushCount)

        // 模拟切回前台静默刷新成功：列数改 2、皮肤改 B 站版式、开启直播与每日推荐
        startupRepo.emit(
            startupConfig(
                skin = SkinId.BILIBILI,
                columns = 2,
                modules = listOf(HomeModule.BANNER, HomeModule.HOT, HomeModule.LIVE),
                pushEnabled = true,
            ),
        )

        val after = viewModel.state.value as HomeUiState.Content
        assertEquals(HomeVariant.CARD_GRID_D, after.variant)
        assertEquals(2, after.columns)
        assertEquals(listOf(9L), after.lives.map { it.id })
        assertTrue(after.pushEnabled)
        assertEquals(4, after.pushCount)
        assertEquals(listOf(1), after.items.map { it.id })
    }

    @Test
    fun `pull refresh startup failure preserves previous good layout`() {
        val initial = startupConfig(skin = SkinId.BILIBILI, columns = 2, pushEnabled = true)
        val startupRepo = ReactiveFakeStartupRepository(initial)
        val viewModel = HomeViewModel(
            repository = FakeVodRepository(AppResult.Success(listOf(vod()))),
            startupRepository = startupRepo,
            continueWatchingRepository = FakeContinueWatchingRepository(),
        )

        val before = viewModel.state.value as HomeUiState.Content
        assertEquals(HomeVariant.CARD_GRID_D, before.variant)
        assertEquals(2, before.columns)

        // 下拉刷新时启动接口失败：绝不能把既有 2 列 + B 站版式退回成默认 3 列
        startupRepo.nextResult = AppResult.Failure(AppError.Network(null))
        viewModel.refresh()

        val after = viewModel.state.value as HomeUiState.Content
        assertEquals(HomeVariant.CARD_GRID_D, after.variant)
        assertEquals(2, after.columns)
        assertTrue(after.pushEnabled)
    }
}

private fun singleLivePage(id: Long, name: String): AppResult<LivePage> = AppResult.Success(
    LivePage(
        items = listOf(LiveChannel(id = id, name = name, cover = null, url = null)),
        total = 1,
        groups = emptyList(),
        hasMore = false,
    ),
)

private class ReactiveFakeStartupRepository(
    initial: StartupConfig,
) : StartupRepository {

    private val _updates = MutableStateFlow<StartupConfig?>(initial)
    override val updates: StateFlow<StartupConfig?> = _updates.asStateFlow()

    var nextResult: AppResult<StartupConfig> = AppResult.Success(initial)

    override fun cached(): StartupConfig? = _updates.value

    override suspend fun load(localThemeOverride: String?): AppResult<StartupConfig> {
        val result = nextResult
        if (result is AppResult.Success) {
            _updates.value = result.value
        }
        return result
    }

    fun emit(config: StartupConfig) {
        nextResult = AppResult.Success(config)
        _updates.value = config
    }
}

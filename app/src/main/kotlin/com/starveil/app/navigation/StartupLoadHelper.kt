package com.starveil.app.navigation

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.starveil.app.AppContainer
import com.starveil.core.common.AppError
import com.starveil.core.common.AppResult
import com.starveil.core.common.DetailSections
import com.starveil.core.model.LoginMethod
import com.starveil.core.model.StartupConfig
import kotlinx.coroutines.delay
import kotlinx.coroutines.withTimeoutOrNull

/**
 * 等启动配置的上限。
 *
 * 冷启动第一次请求要建 TLS 连接，2 秒经常不够。超时不再回落到默认底栏，
 * 而是进入可重试的启动失败页；8 秒是占位页可接受的等待上限。
 */
private const val STARTUP_TIMEOUT_MS = 8_000L

/**
 * 预热播放器前的等待。
 *
 * 建第一台 ExoPlayer 是冷的（600–900ms 主线程），必须等首页真正画出来再付这笔钱：
 * 太早会拖慢首屏，太晚用户可能已经点进详情页了。0.8 秒是「首页首帧已上屏、
 * 用户还在看列表」的典型窗口。
 */
private const val WARM_PLAYER_DELAY_MS = 800L

/** 启动配置加载状态：加载中 / 成功 / 可重试失败。 */
internal sealed interface StartupLoad {
    data object Loading : StartupLoad
    data class Ready(val config: StartupConfig) : StartupLoad
    data class Failed(val message: String) : StartupLoad
}

/** 启动门的当前状态与重试入口。 */
internal data class StartupLoadState(
    val load: StartupLoad,
    val retry: () -> Unit,
)

/**
 * 启动配置加载与前后台热更新。
 *
 * 进程内缓存命中时直接 Ready，不经过启动门；没有缓存时必须等一次真实结果。
 * 失败不再伪装成 Ready(null)——否则 bottomTabSpecs 会退回默认五栏，用户会在断网时
 * 看到一套并不属于这个站的默认 dock。后续切回前台静默刷新成功会通过 `updates` 流
 * 原地覆盖当前配置，刷新失败则保留已有好数据（AGENTS.md 第 9 节）。
 */
@Composable
internal fun rememberStartupLoad(container: AppContainer): StartupLoadState {
    val liveStartup by container.startupRepository.updates.collectAsStateWithLifecycle()
    var attempt by remember(container) { mutableIntStateOf(0) }
    var cookiesReady by remember(container) { mutableStateOf(false) }
    val initialLoad = rememberInitialStartupLoad(container, attempt) { cookiesReady = true }
    val effectiveLoad = liveStartup?.let(StartupLoad::Ready) ?: initialLoad
    val readyConfig = (effectiveLoad as? StartupLoad.Ready)?.config
    // 收尾流程只等会话 Cookie 恢复后执行一次；后续前后台热更新不重复预热播放器或静默建号
    LaunchedEffect(container, cookiesReady, readyConfig != null) {
        if (cookiesReady && readyConfig != null) {
            afterStartupLoaded(container, readyConfig)
        }
    }
    return StartupLoadState(effectiveLoad) { attempt++ }
}

@Composable
private fun rememberInitialStartupLoad(
    container: AppContainer,
    attempt: Int,
    onCookiesRestored: () -> Unit,
): StartupLoad {
    val cached = remember(container) { container.startupRepository.cached() }
    val state by produceState<StartupLoad>(
        initialValue = cached?.let(StartupLoad::Ready) ?: StartupLoad.Loading,
        container,
        attempt,
    ) {
        container.restoreSessionCookies()
        onCookiesRestored()
        if (cached != null) {
            value = StartupLoad.Ready(cached)
            return@produceState
        }
        value = StartupLoad.Loading
        value = when (val result = fetchStartup(container)) {
            is AppResult.Success -> StartupLoad.Ready(result.value)
            is AppResult.Failure -> StartupLoad.Failed(result.error.startupMessage())
        }
    }
    return state
}

/** 拉一次配置；失败保留分类，启动门据此给出不同提示。 */
private suspend fun fetchStartup(container: AppContainer): AppResult<StartupConfig> =
    withTimeoutOrNull(STARTUP_TIMEOUT_MS) { container.startupRepository.load() }
        ?: AppResult.Failure(AppError.Network(null))

private fun AppError.startupMessage(): String = when (this) {
    is AppError.Network -> "无法连接服务器，请检查网络后重试"
    is AppError.Http -> "服务器暂时不可用（$code），请稍后重试"
    is AppError.Business -> message.ifBlank { "启动配置加载失败，请稍后重试" }
    is AppError.Serialization -> "服务器返回的数据无法读取，请稍后重试"
    is AppError.Unknown -> "启动配置加载失败，请稍后重试"
}

/**
 * 配置到手之后的收尾。
 *
 * - 强制登录开启时不做静默设备登录：不然冷启动瞬间就把用户"登录"上了，锁屏永远不出现。
 *   锁屏上有「设备一键登录」按钮，用户点一下照样零输入进 App，只是这一步由他确认。
 * - 资料预取失败不影响启动，下次进"我的"会再拉一次。
 */
private suspend fun afterStartupLoaded(container: AppContainer, config: StartupConfig?) {
    if (shouldSilentSignIn(config)) container.silentDeviceSignIn()
    container.userRepository.loadProfile()
    // 预热详情页内嵌播放器：冷构建落在「点进详情页」那一刻就是能看见的一顿，
    // 挪到首页还在加载的这段时间里，用户感知不到。
    delay(WARM_PLAYER_DELAY_MS)
    container.warmSharedPlayer()
}

/**
 * 这次冷启动该不该顺手把游客变成设备账号。
 *
 * 三个条件同时成立才算：拿到了配置、没开强制登录、后台允许设备登录。
 * 起个名字是因为原来那行 `if` 读不出"这是在判断要不要静默登录"。
 */
private fun shouldSilentSignIn(config: StartupConfig?): Boolean =
    config != null && !config.forceLogin && LoginMethod.DEVICE in config.loginMethods

/** 详情页三块开关：老后端不下发时按全显示。 */
internal fun detailSectionsOf(startup: StartupConfig?): DetailSections =
    startup?.detailSections ?: DetailSections.ALL

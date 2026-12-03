// 文件按主界面内容职责命名，内含顶层 Composable 与配套状态类，不强制与单一类同名
@file:Suppress("MatchingDeclarationName")

package com.starveil.app

import android.content.Context
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.MutableState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.navigation.compose.rememberNavController
import com.starveil.feature.detail.ARG_VOD_ID
import com.starveil.feature.detail.DETAIL_ROUTE_PATTERN
import com.starveil.app.ads.AdSplashGate
import com.starveil.app.cast.CastSessionService
import com.starveil.app.floating.FloatingPermissionDialog
import com.starveil.app.floating.FloatingPlayerManager
import com.starveil.app.navigation.LocalEnterPip
import com.starveil.app.navigation.LocalPlayerBoundsReporter
import com.starveil.app.navigation.PlayerBoundsReporter
import com.starveil.app.navigation.StarveilNavHost
import com.starveil.core.common.AppResult
import com.starveil.core.common.AppearanceMode
import com.starveil.core.designsystem.AppearanceSelection
import com.starveil.core.designsystem.LocalAppearanceSelection
import com.starveil.core.designsystem.LocalFirstScreenReady
import com.starveil.core.designsystem.LocalSkinSelection
import com.starveil.core.designsystem.LocalSplashCovering
import com.starveil.core.designsystem.SkinSelection
import com.starveil.core.designsystem.StarveilTheme
import kotlinx.coroutines.launch

/** 主界面跨层桥接状态，压低 Composable 参数个数（detekt 上限 5 个）。 */
internal data class MainUiBridge(
    val onEnterPip: () -> Unit,
    /**
     * 播放器画面矩形上报：小窗起飞/回落动画的锚点。
     *
     * 参数是裸函数类型（不是 CompositionLocal 里的具名接口）：这一层只做转发，
     * 具名类型留给 [LocalPlayerBoundsReporter] 的读取方。
     */
    val onReportBounds: (android.graphics.Rect?, Boolean) -> Unit,
    val showFloatingPermissionDialog: MutableState<Boolean>,
    val pendingNavRoute: String?,
    val onClearPendingNavRoute: () -> Unit,
)

/** 主题装配 + 导航宿主 + 启动/小窗覆盖层。抽离自 MainActivity 以收敛类规模。 */
@Composable
internal fun MainActivityContent(
    container: AppContainer,
    bridge: MainUiBridge,
) {
    val context = LocalContext.current
    LaunchedEffect(container) {
        container.castRepository.status.collect { CastSessionService.sync(context, it) }
    }
    val serverCode by produceState(initialValue = SplashSkinStore.read(context), container) {
        value = when (val startup = container.startupRepository.load()) {
            is AppResult.Success -> startup.value.skinCode
            is AppResult.Failure -> ""
        }
    }
    val localCode by container.themePreference.skinCode
        .collectAsStateWithLifecycle(initialValue = "")
    val skinCode = localCode.ifEmpty { serverCode }
    LaunchedEffect(skinCode) { SplashSkinStore.write(context, skinCode) }
    val (appearance, darkTheme) = rememberAppearanceState(context, container)

    val scope = rememberCoroutineScope()
    CompositionLocalProvider(
        LocalSkinSelection provides SkinSelection(
            current = localCode,
            effective = skinCode,
            select = { code -> scope.launch { container.themePreference.select(code) } },
        ),
        LocalAppearanceSelection provides AppearanceSelection(
            current = appearance,
            select = { mode -> scope.launch { container.themePreference.selectAppearance(mode) } },
        ),
    ) {
        StarveilTheme(skinCode = skinCode, darkTheme = darkTheme) {
            var splashCovering by remember { mutableStateOf(!AdSplashGate.brandLayerGone()) }
            val armDialogs = remember(container) { { container.dialogScheduler.arm() } }
            CompositionLocalProvider(
                LocalSplashCovering provides splashCovering,
                LocalFirstScreenReady provides armDialogs,
                LocalEnterPip provides bridge.onEnterPip,
                LocalPlayerBoundsReporter provides PlayerBoundsReporter(bridge.onReportBounds),
            ) {
                val navController = rememberNavController()
                LaunchedEffect(bridge.pendingNavRoute) {
                    val route = bridge.pendingNavRoute ?: return@LaunchedEffect
                    val currentEntry = navController.currentBackStackEntry
                    val currentVodId = currentEntry?.arguments?.getInt(ARG_VOD_ID)
                    val isCurrentDetail = currentEntry?.destination?.route == DETAIL_ROUTE_PATTERN
                    val targetVodId = route.removePrefix("detail/").substringBefore('?').toIntOrNull()
                    val isAlreadyAtTarget = isCurrentDetail && targetVodId != null && currentVodId == targetVodId
                    if (!isAlreadyAtTarget) {
                        navController.navigate(route) { launchSingleTop = true }
                    }
                    bridge.onClearPendingNavRoute()
                }
                Box(modifier = Modifier.fillMaxSize()) {
                    StarveilNavHost(container = container, navController = navController)
                    SplashBrandOverlay(onHidden = { splashCovering = false })
                    if (bridge.showFloatingPermissionDialog.value) {
                        FloatingPermissionDialog(
                            onDismiss = { bridge.showFloatingPermissionDialog.value = false },
                            onConfirm = {
                                bridge.showFloatingPermissionDialog.value = false
                                FloatingPlayerManager.requestOverlayPermission(context)
                            },
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun rememberAppearanceState(
    context: Context,
    container: AppContainer,
): Pair<AppearanceMode, Boolean> {
    val appearance by container.themePreference.appearance.collectAsStateWithLifecycle(
        initialValue = SplashSkinStore.readAppearance(context),
    )
    val darkTheme = when (appearance) {
        AppearanceMode.SYSTEM -> isSystemInDarkTheme()
        AppearanceMode.LIGHT -> false
        AppearanceMode.DARK -> true
    }
    LaunchedEffect(appearance) {
        SplashSkinStore.writeAppearance(context, appearance)
    }
    return appearance to darkTheme
}

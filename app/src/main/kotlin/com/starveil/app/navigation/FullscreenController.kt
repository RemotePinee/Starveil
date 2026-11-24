package com.starveil.app.navigation

import android.graphics.Rect
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.runtime.staticCompositionLocalOf

/**
 * 沉浸/全屏状态。
 *
 * 播放器自己只管方向和画面，底栏归 :app；两边通过这个控制器通信，
 * 避免把 NavController 或 Scaffold 状态塞进 feature 模块（AGENTS 第 1 节）。
 */
class FullscreenController {

    var isFullscreen: Boolean by mutableStateOf(false)
        private set

    fun set(value: Boolean) {
        isFullscreen = value
    }
}

val LocalFullscreenController = staticCompositionLocalOf { FullscreenController() }

/** 播放器里用：进入/退出全屏时同步 app 级状态。 */
@Composable
fun rememberFullscreenController(): FullscreenController =
    androidx.compose.runtime.remember { FullscreenController() }

/**
 * 系统画中画的入口。
 *
 * 播放页在 feature 层，进画中画必须调到 Activity 的 enterPictureInPictureMode；
 * feature 不能依赖 :app（AGENTS 第 1 节），所以由 app 层把这个能力挂上来，
 * feature 读 CompositionLocal 调它。
 */
val LocalEnterPip = staticCompositionLocalOf<() -> Unit> { {} }

/**
 * 更新画中画状态（播放器屏幕矩形范围与播放中状态）。
 * 由 InlineDetailPlayer / PlayerEntry 汇报给 MainActivity，用于配置 sourceRectHint 和 autoEnter。
 */
val LocalPipStateUpdater = staticCompositionLocalOf<(Rect?, Boolean) -> Unit> { { _, _ -> } }

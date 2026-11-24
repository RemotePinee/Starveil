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
 * 进"小窗"的入口（方案 B：全局悬浮窗，不是系统 PiP）。
 *
 * 播放页在 feature 层，开悬浮窗要 Activity/Application 上下文与悬浮窗权限；
 * feature 不能依赖 `:app`（AGENTS 第 1 节），所以由 app 层把这个能力挂上来。
 * 名字沿用 PiP：用户眼里它就是"画中画"，换实现不换叫法。
 */
val LocalEnterPip = staticCompositionLocalOf<() -> Unit> { {} }

/**
 * 播放器画面矩形上报（window 坐标 + 是否在播）。
 *
 * 唯一用途是小窗**起飞 / 回落动画的锚点**：从画面所在位置缩放飞出去，回来再缩回同一处。
 * 系统 PiP 时代这个值喂给 `sourceRectHint`，那条路已经随方案 B 废弃。
 */
val LocalPlayerBoundsReporter = staticCompositionLocalOf {
    PlayerBoundsReporter { _, _ -> }
}

/** 上报回调的具名类型：各处调用点读得出这是"报播放器矩形"。 */
fun interface PlayerBoundsReporter {
    fun report(rect: Rect?, isPlaying: Boolean)
}

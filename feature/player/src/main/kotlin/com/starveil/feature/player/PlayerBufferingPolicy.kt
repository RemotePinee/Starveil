package com.starveil.feature.player

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import kotlinx.coroutines.delay

/** 已出画面后的中途缓冲防抖时长：短于此窗口的切片/同步微抖动不弹提示，彻底消除闪烁。 */
internal const val MID_BUFFERING_DEBOUNCE_MS = 400L

/** 首帧前卡死提示阈值：既没时长也没进度，10 秒后给出重试/换线路出口。 */
internal const val STARTUP_STALL_MS = 10_000L

/** 播放中途连续缓冲卡死阈值：12 秒持续无恢复时给出重试/换线路出口。 */
internal const val REBUFFER_STALL_MS = 12_000L

/** 正剧缓冲覆盖层的三种视觉形态：无遮挡 / 首帧前不透明遮罩 / 播放中轻量半透明浮标。 */
internal enum class BufferingVisual {
    None,
    StartupVeil,
    MidPlaybackPill,
}

/**
 * 缓冲视觉判定（纯函数，单测直接覆盖）。
 *
 * - 暂停或未缓冲时一律不遮挡；
 * - 首帧尚未渲染（`!hasStarted`）走不透明 [BufferingVisual.StartupVeil]；
 * - 已出画面后的中途再缓冲，只有持续超过防抖窗口才显示半透明 [BufferingVisual.MidPlaybackPill]，
 *   不盖黑幕、不因毫秒级微抖动闪烁。
 */
internal fun bufferingVisualOf(
    isBuffering: Boolean,
    isPlaying: Boolean,
    hasStarted: Boolean,
    debouncedMidBuffering: Boolean,
): BufferingVisual = when {
    !isBuffering || !isPlaying -> BufferingVisual.None
    !hasStarted -> BufferingVisual.StartupVeil
    debouncedMidBuffering -> BufferingVisual.MidPlaybackPill
    else -> BufferingVisual.None
}

/**
 * 卡死兜底的等待时长（毫秒）；返回 null 表示当前不计卡死超时。
 *
 * - 首帧前（`durationMs == 0L`）保留 10 秒阈值；
 * - 播放中途（`durationMs > 0L`）仅在有意播放时按 12 秒计时，暂停态永不误报线路无响应。
 */
internal fun stallTimeoutMsOf(
    isBuffering: Boolean,
    isPlaying: Boolean,
    durationMs: Long,
): Long? = when {
    !isBuffering -> null
    durationMs == 0L -> STARTUP_STALL_MS
    isPlaying -> REBUFFER_STALL_MS
    else -> null
}

/** 带 400ms 中途防抖的缓冲视觉状态。 */
@Composable
internal fun rememberBufferingVisual(
    isBuffering: Boolean,
    isPlaying: Boolean,
    hasStarted: Boolean,
): BufferingVisual {
    var debouncedMid by remember { mutableStateOf(false) }
    val activeBuffering = isBuffering && isPlaying
    LaunchedEffect(activeBuffering, hasStarted) {
        debouncedMid = false
        if (activeBuffering && hasStarted) {
            delay(MID_BUFFERING_DEBOUNCE_MS)
            debouncedMid = true
        }
    }
    return bufferingVisualOf(
        isBuffering = isBuffering,
        isPlaying = isPlaying,
        hasStarted = hasStarted,
        debouncedMidBuffering = debouncedMid,
    )
}

/** 缓冲卡死检测：首帧前 10 秒、播放中途连续缓冲 12 秒后返回 true。 */
@Composable
internal fun rememberPlaybackStalled(
    isBuffering: Boolean,
    isPlaying: Boolean,
    durationMs: Long,
): Boolean {
    var stalled by remember { mutableStateOf(false) }
    val timeoutMs = stallTimeoutMsOf(isBuffering, isPlaying, durationMs)
    LaunchedEffect(timeoutMs) {
        stalled = false
        if (timeoutMs != null) {
            delay(timeoutMs)
            stalled = true
        }
    }
    return stalled
}

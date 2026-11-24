package com.starveil.core.designsystem

import androidx.compose.runtime.compositionLocalOf

/**
 * 当前是否处于系统画中画模式。
 *
 * 由 MainActivity 的 `onPictureInPictureModeChanged` 写入、经 CompositionLocal 下发到整棵树。
 * 详情页与播放器读它实现「真画中画」：小窗里只留视频面。
 *
 * 为什么必须这么做：系统把**整个 Activity 窗口**缩成小窗，没有任何"只投视频 Surface"
 * 的 API（`sourceRectHint` 只影响进出动画，不裁剪内容）。官方要求进 PiP 时主动隐藏
 * 非视频 UI，见 developer.android.com/develop/ui/views/picture-in-picture。
 *
 * 用 `compositionLocalOf`（非 static）：进入/退出 PiP 时读它的子树必须重组，
 * 把标题、控制层、选集撤掉。默认 false，测试与预览不用提供值。
 */
val LocalIsPipMode = compositionLocalOf { false }

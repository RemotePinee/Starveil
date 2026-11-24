package com.starveil.feature.user

import androidx.compose.runtime.staticCompositionLocalOf

/**
 * 「检查更新」能力的注入点。
 *
 * 在线更新要读后端版本、比对 `BuildConfig.VERSION_CODE`、再用系统 DownloadManager 下载，
 * 这些都在 `:app` 与 `:core:data`；而「我的」页在 `:feature:user`，按 AGENTS 第 1 节
 * 不能反向依赖 `:app`。所以由 app 层把动作挂进来，feature 只负责画一行入口。
 *
 * 默认空实现：预览/测试里没有 app 层时点它什么都不发生，不会崩。
 */
val LocalCheckUpdate = staticCompositionLocalOf { {} }

package com.starveil.core.designsystem.interaction

import androidx.compose.foundation.clickable
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.composed

/**
 * 带触感的点击：把「按下的那一下轻震」收成一处，卡片、按钮共用一个入口。
 *
 * 为什么不是每个调用点自己写 `haptics(HapticKind.Tick); onClick()`：
 * 全站几十处可点区域，散着写必然有人漏、有人写成 LongPress 变成重震；
 * 这里统一走 [rememberHaptics]，降级规则（API 30 以下的 CONFIRM/REJECT 回落）
 * 也只在那一份里维护。
 *
 * 用法：`Modifier.hapticClick { onClick() }`，需要禁用时传 `enabled = false`。
 */
fun Modifier.hapticClick(
    kind: HapticKind = HapticKind.Tick,
    enabled: Boolean = true,
    onClickLabel: String? = null,
    onClick: () -> Unit,
): Modifier = composed {
    val haptics = rememberHaptics()
    clickable(enabled = enabled, onClickLabel = onClickLabel) {
        haptics(kind)
        onClick()
    }
}

/**
 * 同一套触感，但保留调用方自己的 [androidx.compose.foundation.Indication] /
 * [androidx.compose.foundation.interaction.MutableInteractionSource]（例如分类条要自己画指示器）。
 */
@Composable
fun rememberHapticClick(onClick: () -> Unit, kind: HapticKind = HapticKind.Tick): () -> Unit {
    val haptics = rememberHaptics()
    return {
        haptics(kind)
        onClick()
    }
}

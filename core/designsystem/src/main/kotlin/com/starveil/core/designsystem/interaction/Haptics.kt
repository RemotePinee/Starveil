package com.starveil.core.designsystem.interaction

import android.annotation.SuppressLint
import android.content.Context
import android.os.Build
import android.os.VibrationEffect
import android.os.Vibrator
import android.os.VibratorManager
import androidx.compose.runtime.Composable
import androidx.compose.ui.platform.LocalContext

/**
 * 取一个绑定当前上下文的触感入口，用法：`val haptics = rememberHaptics()`。
 *
 * 为什么不用 `View.performHapticFeedback`：那条路受**系统「触摸震动」开关**与机型策略控制，
 * MIUI 上常常整机关掉就一声不响——我们全站点了没反应就是这个原因（应用清单里当时连
 * VIBRATE 权限都没有）。改成直接调 Vibrator，用系统预置的 CLICK 效果：
 * 手感与系统按钮一致，且不受「触摸震动」开关影响。
 *
 * 分档：
 *  - Tick：EFFECT_CLICK（轻点）
 *  - Confirm：EFFECT_CLICK + 稍长，读作"完成"
 *  - Reject：EFFECT_DOUBLE_CLICK
 * API 29 以下没有预置效果，退回一次性短震（长度区分档位）。
 */
@Composable
fun rememberHaptics(): (HapticKind) -> Unit {
    val context = LocalContext.current
    return { kind -> context.vibrate(kind) }
}

private fun Context.vibrator(): Vibrator? =
    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
        getSystemService(VibratorManager::class.java)?.defaultVibrator
    } else {
        // Android 12 以下没有 VibratorManager，只能通过已弃用的 VIBRATOR_SERVICE 获取
        @Suppress("DEPRECATION")
        getSystemService(Context.VIBRATOR_SERVICE) as? Vibrator
    }

/*
 * 权限由 :app 的 AndroidManifest 声明（VIBRATE），清单合并后本模块也拿得到；
 * 这个模块自己没有 manifest，lint 在单模块分析时看不到那条声明，于是报
 * MissingPermission。用 suppress 而不是在 designsystem 里再声明一次权限——
 * 权限声明属于应用壳工程，不该散到库模块。
 */
@SuppressLint("MissingPermission")
private fun Context.vibrate(kind: HapticKind) {
    val vibrator = vibrator() ?: return
    if (!vibrator.hasVibrator()) return
    // 分成两个函数而不是一个 if：VibrationEffect 的重载要 API 26+，
    // 内联写法 lint 无法从 SDK_INT 判断里推断，会报 NewApi。
    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
        vibrator.vibratePredefined(kind)
    } else {
        vibrator.vibrateLegacy(kind)
    }
}

/** API 29+：系统预置效果，手感与系统按钮一致。 */
@SuppressLint("MissingPermission")
@androidx.annotation.RequiresApi(Build.VERSION_CODES.Q)
private fun Vibrator.vibratePredefined(kind: HapticKind) {
    runCatching { vibrate(predefinedEffect(kind)) }
}

/** API 29 以下：一次性短震，按档位区分长度。 */
@SuppressLint("MissingPermission")
@Suppress("DEPRECATION")
private fun Vibrator.vibrateLegacy(kind: HapticKind) {
    runCatching { vibrate(legacyMillis(kind)) }
}

/** API 29+ 的系统预置效果：手感与系统按钮一致。 */
/** API 29+ 的系统预置效果：手感与系统按钮一致（只在 [vibratePredefined] 里调用）。 */
@androidx.annotation.RequiresApi(Build.VERSION_CODES.Q)
private fun predefinedEffect(kind: HapticKind): VibrationEffect =
    VibrationEffect.createPredefined(
        when (kind) {
            HapticKind.Tick -> VibrationEffect.EFFECT_CLICK
            HapticKind.Confirm -> VibrationEffect.EFFECT_CLICK
            HapticKind.Reject -> VibrationEffect.EFFECT_DOUBLE_CLICK
        },
    )

/** API 29 以下没有预置效果：用一次性短震，按档位区分长度。 */
@Suppress("DEPRECATION")
private fun legacyMillis(kind: HapticKind): Long = when (kind) {
    HapticKind.Tick -> 10L
    HapticKind.Confirm -> 15L
    HapticKind.Reject -> 25L
}

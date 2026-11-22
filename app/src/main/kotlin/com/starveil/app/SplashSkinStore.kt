package com.starveil.app

import android.content.Context
import com.starveil.core.common.AppearanceMode

/**
 * 上次生效的皮肤与明暗快照，存 SharedPreferences（同步可读）。
 *
 * 皮肤与明暗要在 Compose 首帧、甚至 Compose 之前（启动窗口 / SplashAdActivity）
 * 就拿到，而 DataStore 与服务端 `app_theme_ui` 都是异步的。所以生效那一刻顺手存一份。
 * 强制登录 / 登录方式不再从这里兜底：启动门拿不到 startup 就直接显示错误页，
 * 不会再先渲染一套默认底栏和默认登录方式。
 */
internal object SplashSkinStore {

    private const val PREFS = "starveil_splash"
    private const val KEY_SKIN = "skin_code"
    private const val KEY_APPEARANCE = "appearance_mode"

    fun read(context: Context): String = prefs(context).getString(KEY_SKIN, "").orEmpty()

    fun write(context: Context, skinCode: String) {
        prefs(context).edit().putString(KEY_SKIN, skinCode).apply()
    }

    /**
     * 明暗偏好的同步副本。
     *
     * 真正的存储是 DataStore（异步），而启动窗口与 `SplashAdActivity` 的底色
     * 必须在 Compose 之前且同步拿到，所以这里再存一份。
     */
    fun readAppearance(context: Context): AppearanceMode =
        AppearanceMode.of(prefs(context).getString(KEY_APPEARANCE, null))

    fun writeAppearance(context: Context, mode: AppearanceMode) {
        prefs(context).edit().putString(KEY_APPEARANCE, mode.code).apply()
    }

    /** 综合用户偏好与系统设置，得出这次要不要深色。 */
    fun isDark(context: Context, systemDark: Boolean): Boolean =
        when (readAppearance(context)) {
            AppearanceMode.LIGHT -> false
            AppearanceMode.DARK -> true
            AppearanceMode.SYSTEM -> systemDark
        }

    private fun prefs(context: Context) =
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
}

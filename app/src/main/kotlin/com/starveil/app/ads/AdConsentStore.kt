package com.starveil.app.ads

import android.content.Context

/**
 * 广告隐私同意状态（本地，同步读）。
 *
 * 为什么必须是本地同步布尔：同意弹窗出现在首帧之后，而聚合 SDK 的初始化发生在
 * `AdProviders.create`（`AppContainer.updateAdPlacements`）。如果同意状态要等网络或
 * DataStore 异步读，第一帧就会带着"未同意"的默认值把 SDK 初始化掉——这正是
 * `StarveilApplication` 注释里承诺不做的事。
 *
 * 取值语义：**只有同意过才算完事**。
 *
 * 以前还有一个"暂不"分支（`asked=true` 且 `granted=false`），实际效果只是不初始化聚合 SDK，
 * 用户看到的广告一模一样，等于给了个假选项。现在删掉该分支：
 * 没同意就一直弹，且弹窗不可关闭（没有 X、返回键与点外部都不消散）。
 */
internal object AdConsentStore {

    private const val PREFS = "starveil_ad_consent"
    private const val KEY_GRANTED = "granted"

    /** 旧版本的"问过了"标记，已废弃；同意时顺手清掉，避免残留误导排查。 */
    private const val KEY_ASKED = "asked"

    fun isGranted(context: Context): Boolean = prefs(context).getBoolean(KEY_GRANTED, false)

    /**
     * 只有同意过才不再弹。
     *
     * 旧版本点过"暂不"的用户（`asked=true, granted=false`）也应该重新被拦——
     * 那个分支已经取消，留着旧记录等于让他们永久跳过隐私确认。
     */
    fun needsPrompt(context: Context): Boolean = !isGranted(context)

    fun grant(context: Context) {
        // 清掉历史遗留的 asked：语义已经并进 granted
        prefs(context).edit().putBoolean(KEY_GRANTED, true).remove(KEY_ASKED).apply()
    }

    private fun prefs(context: Context) =
        context.applicationContext.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
}

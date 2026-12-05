package com.starveil.app.update

import android.content.Context
import com.starveil.core.model.AppVersion

/**
 * 一次“应用内触发自更新”的持久化记录。
 *
 * 覆盖安装自身时系统会杀掉旧进程；新版本进程收到 `MY_PACKAGE_REPLACED`
 * 或安装成功回调时，靠这份记录判断“这次升级是不是我们在应用内发起的”，
 * 避免平时手动 `adb install` 或其他渠道覆盖安装时误弹通知。
 */
internal data class PendingUpdateRecord(
    val targetCode: Int,
    val targetName: String,
    val triggeredAtMs: Long,
    val downloadId: Long,
) {
    /**
     * 判断当前新进程是否应当响应这次覆盖安装。
     *
     * 三个条件缺一不可：目标版本号有效、当前包已升级到目标版本及以上、且在时效窗口内。
     */
    fun shouldHandleUpgrade(currentVersionCode: Int, nowMs: Long): Boolean {
        val elapsed = nowMs - triggeredAtMs
        return targetCode > 0 &&
            currentVersionCode >= targetCode &&
            elapsed in 0L..PENDING_UPDATE_TTL_MS
    }
}

/** 读写应用内更新的待完成标记，落盘用 `commit()` 防止安装杀进程前丢数据。 */
internal object UpdateInstallStore {

    private const val PREF_NAME = "starveil_update_install"
    private const val KEY_TARGET_CODE = "pending_target_code"
    private const val KEY_TARGET_NAME = "pending_target_name"
    private const val KEY_TRIGGERED_AT = "pending_triggered_at_ms"
    private const val KEY_DOWNLOAD_ID = "pending_download_id"

    fun markInstallTriggered(
        context: Context,
        version: AppVersion,
        downloadId: Long,
        nowMs: Long = System.currentTimeMillis(),
    ) {
        prefs(context).edit()
            .putInt(KEY_TARGET_CODE, version.code)
            .putString(KEY_TARGET_NAME, version.name)
            .putLong(KEY_TRIGGERED_AT, nowMs)
            .putLong(KEY_DOWNLOAD_ID, downloadId)
            .commit()
    }

    /**
     * 原子消费待完成标记：无论是否命中都先清空，防止 `STATUS_SUCCESS` 与
     * `MY_PACKAGE_REPLACED` 双回调重复弹通知或拉起页面。
     */
    @Synchronized
    fun consumeIfMatching(
        context: Context,
        currentVersionCode: Int,
        nowMs: Long = System.currentTimeMillis(),
    ): PendingUpdateRecord? {
        val sp = prefs(context)
        val targetCode = sp.getInt(KEY_TARGET_CODE, 0)
        if (targetCode <= 0) return null
        val record = PendingUpdateRecord(
            targetCode = targetCode,
            targetName = sp.getString(KEY_TARGET_NAME, "").orEmpty(),
            triggeredAtMs = sp.getLong(KEY_TRIGGERED_AT, 0L),
            downloadId = sp.getLong(KEY_DOWNLOAD_ID, -1L),
        )
        clear(context)
        return record.takeIf { it.shouldHandleUpgrade(currentVersionCode, nowMs) }
    }

    fun clear(context: Context) {
        prefs(context).edit().clear().commit()
    }

    private fun prefs(context: Context) =
        context.applicationContext.getSharedPreferences(PREF_NAME, Context.MODE_PRIVATE)
}

/** 应用内发起安装后的有效响应窗口（15 分钟，足够用户处理“允许未知来源”授权）。 */
internal const val PENDING_UPDATE_TTL_MS = 15L * 60L * 1000L

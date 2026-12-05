package com.starveil.app.update

import android.Manifest
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import android.provider.Settings
import androidx.core.app.NotificationCompat
import androidx.core.content.ContextCompat
import com.starveil.app.BuildConfig
import com.starveil.app.R
import com.starveil.app.ads.SplashAdActivity

/**
 * 自更新安装完成后的收尾与引导：
 * 1. 清理已下载的旧安装包；
 * 2. 发高优先级横幅通知「已更新至 x.y.z，点击打开」（Android 14–17 合规主兜底）；
 * 3. 尝试直接拉起新版本启动页（已授悬浮窗权限或未拦后台弹窗的机型直接回前台，
 *    进入启动页后会自动撤回上面的通知，不打扰用户）。
 */
internal object PostUpdateNotifier {

    private const val CHANNEL_ID = "starveil_app_update"
    private const val NOTIFICATION_ID = 4102
    private const val REQUEST_CODE_LAUNCH = 4102

    fun onPackageUpdated(context: Context) {
        val appContext = context.applicationContext
        val record = UpdateInstallStore.consumeIfMatching(appContext, BuildConfig.VERSION_CODE)
            ?: return
        ApkInstaller.cleanupDownload(appContext, record.downloadId)
        val versionLabel = record.targetName.ifBlank { BuildConfig.VERSION_NAME }
        showUpdatedNotification(appContext, versionLabel)
        tryAutoLaunch(appContext)
    }

    fun cancel(context: Context) {
        val manager = context.applicationContext.getSystemService(NotificationManager::class.java)
        manager?.cancel(NOTIFICATION_ID)
    }

    private fun showUpdatedNotification(context: Context, versionLabel: String) {
        if (!canPostNotifications(context)) return
        val manager = context.getSystemService(NotificationManager::class.java) ?: return
        ensureChannel(manager)
        val pendingIntent = PendingIntent.getActivity(
            context,
            REQUEST_CODE_LAUNCH,
            launchIntent(context),
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
        val notification = NotificationCompat.Builder(context, CHANNEL_ID)
            .setSmallIcon(R.mipmap.ic_launcher)
            .setContentTitle("Starveil 已更新至 $versionLabel")
            .setContentText("点此立即打开新版本")
            .setContentIntent(pendingIntent)
            .setAutoCancel(true)
            .setCategory(NotificationCompat.CATEGORY_STATUS)
            .setPriority(NotificationCompat.PRIORITY_HIGH)
            .setDefaults(NotificationCompat.DEFAULT_ALL)
            .build()
        runCatching { manager.notify(NOTIFICATION_ID, notification) }
    }

    private fun tryAutoLaunch(context: Context) {
        // Android 10+ 受 BAL 限制：只有已授悬浮窗权限（或 Android 9 及以下）具备官方豁免；
        // 其它机型交由上面的高优先级横幅通知一键拉起，避免静默触发 BAL 拒绝日志。
        val canLaunchFromBackground = Build.VERSION.SDK_INT < Build.VERSION_CODES.Q ||
            Settings.canDrawOverlays(context)
        if (!canLaunchFromBackground) return
        runCatching { context.startActivity(launchIntent(context)) }
    }

    private fun launchIntent(context: Context): Intent =
        Intent(context, SplashAdActivity::class.java).apply {
            action = Intent.ACTION_MAIN
            addCategory(Intent.CATEGORY_LAUNCHER)
            flags = Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP
        }

    private fun canPostNotifications(context: Context): Boolean =
        Build.VERSION.SDK_INT < Build.VERSION_CODES.TIRAMISU ||
            ContextCompat.checkSelfPermission(
                context,
                Manifest.permission.POST_NOTIFICATIONS,
            ) == PackageManager.PERMISSION_GRANTED

    private fun ensureChannel(manager: NotificationManager) {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.O) return
        if (manager.getNotificationChannel(CHANNEL_ID) != null) return
        val channel = NotificationChannel(
            CHANNEL_ID,
            "版本更新",
            NotificationManager.IMPORTANCE_HIGH,
        ).apply {
            description = "应用更新安装完成后的打开提醒"
        }
        manager.createNotificationChannel(channel)
    }
}

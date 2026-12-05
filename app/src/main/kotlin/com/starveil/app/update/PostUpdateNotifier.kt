package com.starveil.app.update

import android.Manifest
import android.app.ActivityOptions
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.media.AudioAttributes
import android.media.RingtoneManager
import android.os.Build
import androidx.core.app.NotificationCompat
import androidx.core.content.ContextCompat
import com.starveil.app.BuildConfig
import com.starveil.app.R
import com.starveil.app.ads.SplashAdActivity

/**
 * 自更新安装完成后的收尾与引导：
 * 1. 清理已下载的旧安装包；
 * 2. 通过显式配置音震与高优分类的新渠道发悬浮横幅通知（适配 HyperOS / ColorOS / OriginOS / AOSP）；
 * 3. 尝试直接拉起新版本启动页，成功进前台后自动撤回通知。
 */
internal object PostUpdateNotifier {

    private const val LEGACY_CHANNEL_ID = "starveil_app_update"
    private const val CHANNEL_ID = "starveil_app_update_v2"
    private const val NOTIFICATION_ID = 4102
    private const val REQUEST_CODE_LAUNCH = 4102
    private val VIBRATION_PATTERN = longArrayOf(0L, 180L)

    fun onPackageUpdated(context: Context) {
        val appContext = context.applicationContext
        val record = UpdateInstallStore.consumeIfMatching(appContext, BuildConfig.VERSION_CODE)
            ?: return
        ApkInstaller.cleanupDownload(appContext, record.downloadId)
        val versionLabel = record.targetName.ifBlank { BuildConfig.VERSION_NAME }
        showUpdatedNotification(appContext, versionLabel)
        tryAutoLaunch(appContext)
    }

    /** 提前注册高优先级通知渠道：部分厂商（vivo / OPPO / 小米）要求渠道在发通知前即已就绪。 */
    fun ensureChannel(context: Context) {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.O) return
        val manager = context.applicationContext.getSystemService(NotificationManager::class.java)
            ?: return
        ensureChannel(manager)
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
            .setContentTitle("星幕已更新至 $versionLabel")
            .setContentText("点此立即打开新版本")
            .setContentIntent(pendingIntent)
            .setAutoCancel(true)
            // CATEGORY_STATUS 在 HyperOS / ColorOS / OriginOS 会被降权不弹悬浮横幅，
            // 改用高优实时消息分类以触发顶部横幅。
            .setCategory(NotificationCompat.CATEGORY_MESSAGE)
            .setVisibility(NotificationCompat.VISIBILITY_PUBLIC)
            .setPriority(NotificationCompat.PRIORITY_HIGH)
            .setDefaults(NotificationCompat.DEFAULT_ALL)
            .build()
        runCatching { manager.notify(NOTIFICATION_ID, notification) }
    }

    private fun tryAutoLaunch(context: Context) {
        val intent = launchIntent(context)
        val pendingIntent = PendingIntent.getActivity(
            context,
            REQUEST_CODE_LAUNCH,
            intent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
        val options = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            // API 34+ 显式声明允许 PendingIntent 启动前台；ROM 拦截时由上方横幅通知兜底
            @Suppress("DEPRECATION")
            ActivityOptions.makeBasic().apply {
                setPendingIntentBackgroundActivityStartMode(
                    ActivityOptions.MODE_BACKGROUND_ACTIVITY_START_ALLOWED,
                )
            }.toBundle()
        } else {
            null
        }
        val sent = runCatching {
            pendingIntent.send(context, 0, null, null, null, null, options)
        }.isSuccess
        if (!sent) {
            runCatching { context.startActivity(intent) }
        }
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
        // 清掉旧版未配音震的渠道，避免系统设置里出现两条“版本更新”
        manager.deleteNotificationChannel(LEGACY_CHANNEL_ID)
        if (manager.getNotificationChannel(CHANNEL_ID) != null) return
        val soundUri = RingtoneManager.getDefaultUri(RingtoneManager.TYPE_NOTIFICATION)
        val audioAttributes = AudioAttributes.Builder()
            .setUsage(AudioAttributes.USAGE_NOTIFICATION)
            .setContentType(AudioAttributes.CONTENT_TYPE_SONIFICATION)
            .build()
        val channel = NotificationChannel(
            CHANNEL_ID,
            "版本更新",
            NotificationManager.IMPORTANCE_HIGH,
        ).apply {
            description = "应用更新安装完成后的悬浮打开提醒"
            enableLights(true)
            enableVibration(true)
            vibrationPattern = VIBRATION_PATTERN
            lockscreenVisibility = Notification.VISIBILITY_PUBLIC
            setSound(soundUri, audioAttributes)
        }
        manager.createNotificationChannel(channel)
    }
}

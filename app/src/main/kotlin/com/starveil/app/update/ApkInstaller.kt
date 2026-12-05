package com.starveil.app.update

import android.app.DownloadManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.PackageInstaller
import android.net.Uri
import android.os.Build
import android.os.Environment
import android.os.ParcelFileDescriptor
import com.starveil.core.model.AppVersion
import java.io.File
import java.io.FileInputStream
import java.security.MessageDigest

/**
 * APK 下载与安装。
 *
 * 下载沿用系统 `DownloadManager`（切后台继续跑、自带通知栏进度）；
 * 安装主路径使用 `PackageInstaller` Session API（Android 9+ 官方推荐，减少国产 ROM
 * 劫持 `ACTION_VIEW` 后吞掉「打开」按钮或卡死弹窗的问题），异常时自动回退 `ACTION_VIEW`。
 */
object ApkInstaller {

    private const val APK_NAME = "starveil-update.apk"
    private const val APK_MIME = "application/vnd.android.package-archive"
    private const val SESSION_ENTRY_NAME = "starveil_update.apk"
    private const val BUFFER_SIZE = 8 * 1024

    /** 入队下载；返回 downloadId，-1 表示地址非法或入队失败。 */
    fun enqueue(context: Context, version: AppVersion): Long {
        // 明文地址直接拒绝：更新包是最典型的中间人目标，这里不开洞
        if (!version.url.startsWith("https://")) return -1L
        deleteStaleApk(context)
        val request = DownloadManager.Request(Uri.parse(version.url))
            .setTitle("Starveil ${version.name}".trim())
            .setMimeType(APK_MIME)
            .setDestinationInExternalFilesDir(context, Environment.DIRECTORY_DOWNLOADS, APK_NAME)
            .setNotificationVisibility(
                DownloadManager.Request.VISIBILITY_VISIBLE_NOTIFY_COMPLETED,
            )
        return runCatching {
            (context.getSystemService(Context.DOWNLOAD_SERVICE) as DownloadManager).enqueue(request)
        }.getOrDefault(-1L)
    }

    /**
     * 校验已下载的 APK 并拉起安装。返回 false 表示校验不通过或无法读取安装包。
     *
     * 调用方应在 IO 线程调用，避免 12MB+ SHA-256 与会话写入卡住主线程。
     */
    fun install(context: Context, downloadId: Long, version: AppVersion): Boolean {
        val appContext = context.applicationContext
        // 后端给了校验值才校验；校验不过宁可不更新，也不装来源不明的包
        val canProceed = downloadId > 0L &&
            (version.sha256.isBlank() || sha256Matches(appContext, downloadId, version.sha256))
        if (!canProceed) return false
        UpdateInstallStore.markInstallTriggered(appContext, version, downloadId)
        val committed = installWithPackageInstaller(appContext, downloadId) ||
            launchLegacyInstaller(appContext, downloadId)
        if (!committed) UpdateInstallStore.clear(appContext)
        return committed
    }

    /** 安装完成后删除系统下载记录与本地 APK 文件，避免占用用户存储。 */
    fun cleanupDownload(context: Context, downloadId: Long) {
        if (downloadId > 0L) {
            runCatching {
                val manager = context.getSystemService(Context.DOWNLOAD_SERVICE) as DownloadManager
                manager.remove(downloadId)
            }
        }
        deleteStaleApk(context)
    }

    /** 下载完成的广播只给 id，要和入队时记下的那个比对，避免误装别的任务。 */
    fun isOurs(ourId: Long, finishedId: Long): Boolean = ourId > 0L && ourId == finishedId

    /**
     * 查一次下载进度。
     *
     * DownloadManager 不推进度，只能轮询它自己的查询接口（系统通知栏也是这么做的）。
     * 返回 null 表示任务不存在/已被清理。
     */
    fun progress(context: Context, downloadId: Long): DownloadState? {
        if (downloadId <= 0L) return null
        val manager = context.getSystemService(Context.DOWNLOAD_SERVICE) as DownloadManager
        return runCatching {
            manager.query(DownloadManager.Query().setFilterById(downloadId)).use { cursor ->
                if (!cursor.moveToFirst()) return@use null
                val status = cursor.getInt(cursor.getColumnIndexOrThrow(DownloadManager.COLUMN_STATUS))
                val done = cursor.getLong(
                    cursor.getColumnIndexOrThrow(DownloadManager.COLUMN_BYTES_DOWNLOADED_SO_FAR),
                )
                val total = cursor.getLong(
                    cursor.getColumnIndexOrThrow(DownloadManager.COLUMN_TOTAL_SIZE_BYTES),
                )
                DownloadState(status = status, downloaded = done, total = total)
            }
        }.getOrNull()
    }

    /** 一次下载的快照：状态码直接沿用 [DownloadManager] 的常量。 */
    data class DownloadState(val status: Int, val downloaded: Long, val total: Long) {
        val isRunning: Boolean
            get() = status == DownloadManager.STATUS_RUNNING || status == DownloadManager.STATUS_PENDING

        val isDone: Boolean get() = status == DownloadManager.STATUS_SUCCESSFUL

        val isFailed: Boolean
            get() = status == DownloadManager.STATUS_FAILED

        /** 0..1；总长未知（连接没给 content-length）时返回 null，UI 用不确定进度。 */
        val fraction: Float?
            get() = if (total > 0L) (downloaded.toFloat() / total).coerceIn(0f, 1f) else null
    }

    private fun installWithPackageInstaller(context: Context, downloadId: Long): Boolean {
        val manager = context.getSystemService(Context.DOWNLOAD_SERVICE) as DownloadManager
        val installer = context.packageManager.packageInstaller
        var sessionId = -1
        return runCatching {
            val descriptor = manager.openDownloadedFile(downloadId)
            descriptor.use { pfd ->
                sessionId = installer.createSession(buildSessionParams(context))
                installer.openSession(sessionId).use { session ->
                    writeApkToSession(pfd, session)
                    session.commit(buildStatusIntent(context, sessionId).intentSender)
                }
            }
            true
        }.onFailure {
            if (sessionId >= 0) runCatching { installer.abandonSession(sessionId) }
        }.getOrDefault(false)
    }

    private fun buildSessionParams(context: Context): PackageInstaller.SessionParams =
        PackageInstaller.SessionParams(PackageInstaller.SessionParams.MODE_FULL_INSTALL).apply {
            setAppPackageName(context.packageName)
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                // 系统允许免二次确认时顺便放行；不满足条件时系统照常回 STATUS_PENDING_USER_ACTION
                setRequireUserAction(PackageInstaller.SessionParams.USER_ACTION_NOT_REQUIRED)
            }
        }

    private fun writeApkToSession(
        descriptor: ParcelFileDescriptor,
        session: PackageInstaller.Session,
    ) {
        val sizeBytes = descriptor.statSize.takeIf { it > 0L } ?: -1L
        FileInputStream(descriptor.fileDescriptor).use { input ->
            session.openWrite(SESSION_ENTRY_NAME, 0L, sizeBytes).use { output ->
                input.copyTo(output, BUFFER_SIZE)
                session.fsync(output)
            }
        }
    }

    private fun buildStatusIntent(context: Context, sessionId: Int): PendingIntent {
        // Android 14+ 规定 FLAG_MUTABLE 的 PendingIntent 必须使用显式 Component
        val intent = Intent(context, PackageInstallStatusReceiver::class.java).apply {
            action = PackageInstallStatusReceiver.ACTION_INSTALL_STATUS
        }
        val flags = PendingIntent.FLAG_UPDATE_CURRENT or if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            PendingIntent.FLAG_MUTABLE
        } else {
            0
        }
        return PendingIntent.getBroadcast(context, sessionId, intent, flags)
    }

    /** 兜底路径：个别魔改 ROM 若拒绝 PackageInstaller，退回传统系统安装器。 */
    private fun launchLegacyInstaller(context: Context, downloadId: Long): Boolean {
        val manager = context.getSystemService(Context.DOWNLOAD_SERVICE) as DownloadManager
        val uri = manager.getUriForDownloadedFile(downloadId) ?: return false
        val intent = Intent(Intent.ACTION_VIEW)
            .setDataAndType(uri, APK_MIME)
            .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_ACTIVITY_NEW_TASK)
        return runCatching {
            context.startActivity(intent)
            true
        }.getOrDefault(false)
    }

    private fun deleteStaleApk(context: Context) {
        runCatching {
            val dir = context.getExternalFilesDir(Environment.DIRECTORY_DOWNLOADS) ?: return
            val file = File(dir, APK_NAME)
            if (file.exists()) file.delete()
        }
    }

    private fun sha256Matches(context: Context, downloadId: Long, expected: String): Boolean =
        runCatching {
            val manager = context.getSystemService(Context.DOWNLOAD_SERVICE) as DownloadManager
            manager.openDownloadedFile(downloadId).use { descriptor ->
                computeSha256(descriptor).equals(expected.trim(), ignoreCase = true)
            }
        }.getOrDefault(false)

    private fun computeSha256(descriptor: ParcelFileDescriptor): String {
        val digest = MessageDigest.getInstance("SHA-256")
        FileInputStream(descriptor.fileDescriptor).use { stream ->
            val buffer = ByteArray(BUFFER_SIZE)
            var read = stream.read(buffer)
            while (read > 0) {
                digest.update(buffer, 0, read)
                read = stream.read(buffer)
            }
        }
        return digest.digest().joinToString("") { "%02x".format(it) }
    }
}

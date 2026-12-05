package com.starveil.app.update

import android.Manifest
import android.content.Context
import android.content.pm.PackageManager
import android.os.Build
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.platform.LocalContext
import androidx.core.content.ContextCompat
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.starveil.app.dialog.AppDialogKind
import com.starveil.app.dialog.DialogRequest
import com.starveil.app.dialog.DialogScheduler
import com.starveil.core.data.UpdateRepository
import com.starveil.core.model.AppVersion
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.withContext

/**
 * 在线更新的宿主：启动时问一次后端的最新版本，`我的 → 检查更新`再按需问一次。
 *
 * 产品规则（别挪进 UI 里）：
 * 1. **弹窗不可关**：没有右上角 X，点空白与返回键都不生效；
 *    唯一出口是「稍后再说」，而它**只在开始下载前**出现。
 * 2. **下载中不给任何关闭入口**：进度、状态、按钮全部锁住。
 * 3. 下载完成**直接拉起系统安装器**，不要求用户再点一次。
 * 4. 强制更新（`force = true`）连「稍后再说」都不给。
 *
 * 状态与规则在 [UpdatePromptState]，视觉在 `UpdateDialog.kt`，这里只做接线。
 */
@Composable
internal fun UpdatePromptHost(
    repository: UpdateRepository,
    scheduler: DialogScheduler,
    checkSignal: UpdateCheckSignal,
) {
    val context = LocalContext.current
    val state = remember(repository) { UpdatePromptState(repository) }

    LaunchedEffect(state) { state.checkOnLaunch() }
    LaunchedEffect(checkSignal.count) {
        // 初始组合也会跑一次（count == 0），跳过它，避免和启动检查重复打接口
        if (checkSignal.count > 0) state.checkByUser()
    }
    UpdateDownloadEffects(context = context, state = state)

    state.notice?.let { text -> NoticeDialog(text = text, onDismiss = state::dismissNotice) }
    UpdateOfferDialog(state = state, scheduler = scheduler)
}

/**
 * 下载进度与自动安装。
 *
 * DownloadManager 不推进度，只能轮询它自己的查询接口（系统通知栏也是这么做的）。
 * 一旦查到结束（成功或失败）就退出轮询，别让一个 while 常驻在组合里。
 */
@Composable
private fun UpdateDownloadEffects(context: Context, state: UpdatePromptState) {
    val id = state.downloadId
    LaunchedEffect(id) {
        val downloadId = id ?: return@LaunchedEffect
        val version = state.offering ?: return@LaunchedEffect
        pollDownload(context = context, state = state, downloadId = downloadId, version = version)
    }
    LaunchedEffect(state) {
        UpdateInstallOutcomeBus.events.collect { outcome ->
            when (outcome) {
                InstallOutcome.Aborted -> state.resetAfterCancel()
                InstallOutcome.Failed -> state.markFailed()
            }
        }
    }
}

/**
 * 轮询到下载结束。查到任务消失（被系统清掉）或失败就切回可重试态，不再继续打查询。
 * 成功后在 IO 线程完成 SHA-256 校验与 PackageInstaller 提交。
 */
private suspend fun pollDownload(
    context: Context,
    state: UpdatePromptState,
    downloadId: Long,
    version: AppVersion,
) {
    var snapshot = ApkInstaller.progress(context, downloadId)
    while (snapshot.isRunning()) {
        // 取局部引用：snapshot 是循环里会被改写的 var，不能直接智能转换
        snapshot?.let { state.reportProgress(it.fraction) }
        delay(PROGRESS_POLL_MS)
        snapshot = ApkInstaller.progress(context, downloadId)
    }
    if (snapshot?.isDone == true) {
        state.reportProgress(1f)
        state.markInstalling()
        val launched = withContext(Dispatchers.IO) {
            ApkInstaller.install(context, downloadId, version)
        }
        if (!launched) state.markFailed()
    } else {
        state.markFailed()
    }
}

/** 还在下载：任务存在且既没成功也没失败。 */
private fun ApkInstaller.DownloadState?.isRunning(): Boolean =
    this?.let { !it.isDone && !it.isFailed } ?: false

/** 排进弹窗队列，轮到自己时才画出来。 */
@Composable
private fun UpdateOfferDialog(state: UpdatePromptState, scheduler: DialogScheduler) {
    val context = LocalContext.current
    val offering = state.offering ?: return
    val kind = if (offering.force) AppDialogKind.ForceUpdate else AppDialogKind.Update
    val request = DialogRequest(kind = kind, key = "${kind.name}:${offering.code}")
    // 用户主动检查进来的，跳过 24h 冷却：否则"点了没反应"
    LaunchedEffect(request.key) { scheduler.offer(request, fromUser = true) }
    val current by scheduler.current.collectAsStateWithLifecycle()
    // 排队器说"还没轮到你"时什么都不画，请求留在队里等前面的弹窗处理完
    if (current?.key != request.key) return
    val notificationLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.RequestPermission(),
        onResult = {},
    )
    UpdateDialog(
        version = offering,
        stage = state.stage,
        callbacks = UpdateCallbacks(
            onStartDownload = {
                requestNotificationPermissionIfNeeded(context) {
                    notificationLauncher.launch(Manifest.permission.POST_NOTIFICATIONS)
                }
                state.startDownload(ApkInstaller.enqueue(context, offering))
            },
            onLater = {
                scheduler.complete(request)
                state.dismissOffer()
            },
        ),
    )
}

/**
 * Android 13+ 通知权限是运行时权限，且项目其它页面未申请过；
 * 点「立即更新」时顺手申请一次，保证下载栏进度与装完“点击打开”横幅能正常弹出。
 */
private fun requestNotificationPermissionIfNeeded(context: Context, launch: () -> Unit) {
    if (Build.VERSION.SDK_INT < Build.VERSION_CODES.TIRAMISU) return
    val granted = ContextCompat.checkSelfPermission(
        context,
        Manifest.permission.POST_NOTIFICATIONS,
    ) == PackageManager.PERMISSION_GRANTED
    if (!granted) launch()
}

/** 弹窗上的两个动作，打包成一个参数（detekt 参数上限 5）。 */
internal data class UpdateCallbacks(
    val onStartDownload: () -> Unit,
    val onLater: () -> Unit,
)

private const val PROGRESS_POLL_MS = 400L

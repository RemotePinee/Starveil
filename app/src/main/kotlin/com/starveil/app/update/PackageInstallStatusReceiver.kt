package com.starveil.app.update

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.pm.PackageInstaller
import androidx.core.content.IntentCompat
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.asSharedFlow

/**
 * 接收 `PackageInstaller.Session.commit(...)` 的安装状态回调。
 *
 * - `STATUS_PENDING_USER_ACTION`：拉起系统原生安装确认弹窗；
 * - `STATUS_SUCCESS`：触发装完收尾（与 `MY_PACKAGE_REPLACED` 共享原子消费，不会重复通知）；
 * - `STATUS_FAILURE_ABORTED` / 其它失败：清除待完成标记并通知前台弹窗复位，避免永久卡在“正在安装…”。
 */
class PackageInstallStatusReceiver : BroadcastReceiver() {

    override fun onReceive(context: Context, intent: Intent?) {
        if (intent?.action != ACTION_INSTALL_STATUS) return
        when (intent.getIntExtra(PackageInstaller.EXTRA_STATUS, PackageInstaller.STATUS_FAILURE)) {
            PackageInstaller.STATUS_PENDING_USER_ACTION -> launchConfirmation(context, intent)
            PackageInstaller.STATUS_SUCCESS -> PostUpdateNotifier.onPackageUpdated(context)
            PackageInstaller.STATUS_FAILURE_ABORTED -> {
                UpdateInstallStore.clear(context)
                UpdateInstallOutcomeBus.emit(InstallOutcome.Aborted)
            }
            else -> {
                UpdateInstallStore.clear(context)
                UpdateInstallOutcomeBus.emit(InstallOutcome.Failed)
            }
        }
    }

    private fun launchConfirmation(context: Context, intent: Intent) {
        val confirm = IntentCompat.getParcelableExtra(intent, Intent.EXTRA_INTENT, Intent::class.java)
            ?: run {
                UpdateInstallStore.clear(context)
                UpdateInstallOutcomeBus.emit(InstallOutcome.Failed)
                return
            }
        confirm.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        runCatching { context.startActivity(confirm) }.onFailure {
            UpdateInstallStore.clear(context)
            UpdateInstallOutcomeBus.emit(InstallOutcome.Failed)
        }
    }

    companion object {
        const val ACTION_INSTALL_STATUS = "com.starveil.app.action.UPDATE_INSTALL_STATUS"
    }
}

/** 一次 `PackageInstaller` 会话的非成功结局，用来把前台弹窗从“正在安装…”拉回可操作状态。 */
internal enum class InstallOutcome {
    Aborted,
    Failed,
}

/** 进程内安装结果事件通道：只服务当前可见的更新弹窗，不跨进程持久。 */
internal object UpdateInstallOutcomeBus {

    private val _events = MutableSharedFlow<InstallOutcome>(extraBufferCapacity = 4)
    val events: SharedFlow<InstallOutcome> = _events.asSharedFlow()

    fun emit(outcome: InstallOutcome) {
        _events.tryEmit(outcome)
    }
}

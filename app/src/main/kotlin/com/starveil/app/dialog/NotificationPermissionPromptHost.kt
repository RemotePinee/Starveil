package com.starveil.app.dialog

import android.Manifest
import android.content.Context
import android.content.pm.PackageManager
import android.os.Build
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalContext
import androidx.core.content.ContextCompat
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.starveil.app.update.PostUpdateNotifier

/**
 * 打开应用进入首页后检测通知权限（Android 13+）。
 *
 * 未授权时通过 [DialogScheduler] 排队（避免压在开屏或隐私/更新弹窗上），
 * 轮到自己后直接调起系统原生 `POST_NOTIFICATIONS` 授权弹窗，不再套一层自定义弹窗。
 */
@Composable
internal fun NotificationPermissionPromptHost(
    scheduler: DialogScheduler,
    onHome: Boolean,
    locked: Boolean,
) {
    if (Build.VERSION.SDK_INT < Build.VERSION_CODES.TIRAMISU) return
    val context = LocalContext.current
    val request = remember {
        DialogRequest(AppDialogKind.NotificationPermission, NOTIFICATION_PERMISSION_KEY)
    }
    var launched by remember { mutableStateOf(false) }
    val permissionLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.RequestPermission(),
        onResult = { granted ->
            launched = false
            if (granted) PostUpdateNotifier.ensureChannel(context)
            scheduler.complete(request)
        },
    )
    LaunchedEffect(onHome, locked) {
        val visibleHome = onHome && !locked
        if (visibleHome && !hasNotificationPermission(context)) {
            scheduler.offer(request)
        } else {
            if (hasNotificationPermission(context)) PostUpdateNotifier.ensureChannel(context)
            scheduler.withdraw(NOTIFICATION_PERMISSION_KEY)
        }
    }
    val current by scheduler.current.collectAsStateWithLifecycle()
    val isMyTurn = current?.key == NOTIFICATION_PERMISSION_KEY
    LaunchedEffect(isMyTurn) {
        if (isMyTurn && !launched) {
            launched = true
            permissionLauncher.launch(Manifest.permission.POST_NOTIFICATIONS)
        }
    }
}

private fun hasNotificationPermission(context: Context): Boolean =
    Build.VERSION.SDK_INT < Build.VERSION_CODES.TIRAMISU ||
        ContextCompat.checkSelfPermission(
            context,
            Manifest.permission.POST_NOTIFICATIONS,
        ) == PackageManager.PERMISSION_GRANTED

private const val NOTIFICATION_PERMISSION_KEY = "permission:notification"

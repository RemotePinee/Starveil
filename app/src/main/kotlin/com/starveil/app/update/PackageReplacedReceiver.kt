package com.starveil.app.update

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent

/**
 * 覆盖安装自身完成后的系统回调。
 *
 * 声明 `android:exported="false"` 仍可接收系统发出的受保护广播
 * `ACTION_MY_PACKAGE_REPLACED`，同时防止第三方应用伪造广播。
 */
class PackageReplacedReceiver : BroadcastReceiver() {

    override fun onReceive(context: Context, intent: Intent?) {
        if (intent?.action != Intent.ACTION_MY_PACKAGE_REPLACED) return
        PostUpdateNotifier.onPackageUpdated(context)
    }
}

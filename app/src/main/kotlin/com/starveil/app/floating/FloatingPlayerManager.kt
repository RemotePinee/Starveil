package com.starveil.app.floating

import android.content.Context
import android.content.Intent
import android.graphics.PixelFormat
import android.net.Uri
import android.os.Build
import android.provider.Settings
import android.view.Gravity
import android.view.WindowManager
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue

/**
 * 方案 B：全局悬浮窗管理器。
 *
 * 负责与系统的 WindowManager 交互，添加/移除全局小窗，管理前台服务。
 */
object FloatingPlayerManager {

    var isFloating: Boolean by mutableStateOf(false)
        private set

    var currentSession: FloatingSession? by mutableStateOf(null)
        private set

    private var floatingView: FloatingPlayerView? = null
    private var windowManager: WindowManager? = null
    private var appContext: Context? = null

    fun checkOverlayPermission(context: Context): Boolean =
        Settings.canDrawOverlays(context)

    fun requestOverlayPermission(context: Context) {
        val intent = Intent(
            Settings.ACTION_MANAGE_OVERLAY_PERMISSION,
            Uri.parse("package:${context.packageName}"),
        ).apply {
            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        }
        context.startActivity(intent)
    }

    fun show(
        context: Context,
        session: FloatingSession,
        onReturn: (FloatingSession) -> Unit,
    ) {
        if (!checkOverlayPermission(context)) return
        dismiss(stopPlayback = false)

        val app = context.applicationContext
        appContext = app
        val wm = app.getSystemService(Context.WINDOW_SERVICE) as? WindowManager ?: return
        windowManager = wm

        val params = buildLayoutParams(app, session.engine.videoAspectRatio)
        val callbacks = FloatingPlayerCallbacks(
            onClose = { dismiss(stopPlayback = true) },
            onReturn = {
                val s = currentSession
                dismiss(stopPlayback = false)
                if (s != null) onReturn(s)
            },
        )
        val view = FloatingPlayerView(app, session, FloatingHost(wm, params), callbacks)
        try {
            wm.addView(view, params)
            floatingView = view
            currentSession = session
            isFloating = true
            FloatingPlayerService.start(app, session.title)
        } catch (_: Exception) {
            view.release()
        }
    }

    private fun buildLayoutParams(app: Context, videoRatio: Float): WindowManager.LayoutParams {
        val density = app.resources.displayMetrics.density
        val metrics = app.resources.displayMetrics
        val portraitWidth = minOf(metrics.widthPixels, metrics.heightPixels)
        val portraitHeight = maxOf(metrics.widthPixels, metrics.heightPixels)

        val isVertical = videoRatio in 0.01f..0.9f
        val containerRatio = if (isVertical) {
            videoRatio.coerceIn(0.5625f, 0.75f)
        } else {
            16f / 9f
        }
        val widthDp = if (isVertical) {
            160f
        } else {
            (portraitWidth / density * 0.65f).coerceIn(252f, 280f)
        }
        val widthPx = (density * widthDp).toInt()
        val heightPx = (widthPx / containerRatio).toInt()
        val margin = (density * 16).toInt()

        val layoutType = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            WindowManager.LayoutParams.TYPE_APPLICATION_OVERLAY
        } else {
            @Suppress("DEPRECATION")
            WindowManager.LayoutParams.TYPE_PHONE
        }

        return WindowManager.LayoutParams(
            widthPx,
            heightPx,
            layoutType,
            WindowManager.LayoutParams.FLAG_NOT_FOCUSABLE or
                WindowManager.LayoutParams.FLAG_LAYOUT_NO_LIMITS or
                WindowManager.LayoutParams.FLAG_HARDWARE_ACCELERATED,
            PixelFormat.TRANSLUCENT,
        ).apply {
            gravity = Gravity.TOP or Gravity.START
            x = portraitWidth - widthPx - margin
            y = (density * 120).toInt().coerceIn(margin, portraitHeight - heightPx - margin)
        }
    }

    fun dismiss(stopPlayback: Boolean = false) {
        val view = floatingView
        val wm = windowManager
        if (view != null && wm != null) {
            try {
                wm.removeView(view)
            } catch (_: Exception) {}
            view.release()
        }
        floatingView = null
        windowManager = null

        val session = currentSession
        if (stopPlayback && session != null) {
            session.engine.stop()
            FloatingSessionTracker.currentSession = null
        }
        currentSession = null
        isFloating = false
        appContext?.let { FloatingPlayerService.stop(it) }
    }
}

package com.starveil.app.floating

import android.animation.Animator
import android.animation.AnimatorListenerAdapter
import android.animation.ValueAnimator
import android.content.Context
import android.content.Intent
import android.graphics.PixelFormat
import android.graphics.Rect
import android.net.Uri
import android.os.Build
import android.provider.Settings
import android.view.Gravity
import android.view.View
import android.view.WindowManager
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.core.view.animation.PathInterpolatorCompat

/** 小窗起飞时长：够看清"从画面飞出来"，又不至于点按后觉得慢。 */
private const val ENTER_DURATION_MS = 280L

/** 回落到详情页的收起时长：比起飞短，返回操作要跟手。 */
private const val EXIT_DURATION_MS = 180L

/** 有锚点时最小的起始缩放：再小就看不清是从播放器飞出来的，只剩一个点。 */
private const val MIN_START_SCALE = 0.3f

/** 没有锚点时的起始缩放：原地轻微放大淡入。 */
private const val NO_ANCHOR_START_SCALE = 0.86f

/** 收起时的目标缩放：略小于 1，读起来像"收进画面里"而不是直接消失。 */
private const val EXIT_END_SCALE = 0.86f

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

    var isReturningToDetail: Boolean by mutableStateOf(false)

    private var floatingView: FloatingPlayerView? = null
    private var windowManager: WindowManager? = null
    private var appContext: Context? = null

    /**
     * 播放器画面在窗口里的矩形（window 坐标）。
     *
     * 小窗动画的锚点：收起时缩回这里、展开时也从这里飞出来。
     * 由播放页每次布局变化上报（`LocalPlayerBoundsReporter`），activity 重建后会被重新写入。
     */
    private var anchorRect: Rect? = null

    fun updateAnchor(rect: Rect?) {
        anchorRect = rect
    }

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
        session.engine.isFloating = true
        isReturningToDetail = false

        val app = context.applicationContext
        appContext = app
        val wm = app.getSystemService(Context.WINDOW_SERVICE) as? WindowManager ?: return
        windowManager = wm

        val params = buildLayoutParams(app, session.engine.videoAspectRatio)
        val callbacks = FloatingPlayerCallbacks(
            onClose = { animateOut { dismiss(stopPlayback = true) } },
            onReturn = {
                val s = currentSession
                isReturningToDetail = true
                // 先收再跳：动画跑完才移除窗口并导航，
                // 避免"小窗还在、详情页已经开始重建播放器"两条路抢同一个 Surface
                animateOut {
                    removeFloatingView()
                    if (s != null) onReturn(s)
                }
            },
        )
        val view = FloatingPlayerView(app, session, FloatingHost(wm, params), callbacks)
        try {
            wm.addView(view, params)
            floatingView = view
            currentSession = session
            isFloating = true
            FloatingPlayerService.start(app, session.title)
            playEnterAnimation(view, params, wm)
        } catch (_: Exception) {
            view.release(stopPlayback = true)
        }
    }

    /**
     * 起飞动画：从播放器画面所在位置缩放飞到右上角。
     *
     * 窗口位置只能靠反复 `updateViewLayout` 来动（View 的 x/y 对 WindowManager 无效），
     * 所以位置与缩放共用一个 ValueAnimator：两者同步到站，不会一个停了另一个还在走。
     * 拿不到锚点（页面还没布局就点、或从通知直接起小窗）时退化为原地放大淡入。
     */
    private fun playEnterAnimation(
        view: View,
        params: WindowManager.LayoutParams,
        wm: WindowManager,
    ) {
        val targetX = params.x
        val targetY = params.y
        val anchor = anchorRect?.takeIf { it.width() > 0 && it.height() > 0 }
        val startScale = anchor
            ?.let { (it.width().toFloat() / params.width).coerceIn(MIN_START_SCALE, 1f) }
            ?: NO_ANCHOR_START_SCALE
        // 中心对齐：从视频正中飞出来，而不是从左上角窜出来
        val fromX = anchor?.let { it.left - (params.width - it.width()) / 2 } ?: targetX
        val fromY = anchor?.let { it.top - (params.height - it.height()) / 2 } ?: targetY

        view.pivotX = params.width / 2f
        view.pivotY = params.height / 2f
        view.scaleX = startScale
        view.scaleY = startScale
        view.alpha = 0f
        params.x = fromX
        params.y = fromY
        runCatching { wm.updateViewLayout(view, params) }

        ValueAnimator.ofFloat(0f, 1f).apply {
            duration = ENTER_DURATION_MS
            interpolator = PathInterpolatorCompat.create(0.2f, 0f, 0f, 1f)
            addUpdateListener { animator ->
                val progress = animator.animatedValue as Float
                val scale = startScale + (1f - startScale) * progress
                view.scaleX = scale
                view.scaleY = scale
                view.alpha = progress
                params.x = (fromX + (targetX - fromX) * progress).toInt()
                params.y = (fromY + (targetY - fromY) * progress).toInt()
                runCatching { wm.updateViewLayout(view, params) }
            }
            addListener(object : AnimatorListenerAdapter() {
                override fun onAnimationEnd(animation: Animator) {
                    params.x = targetX
                    params.y = targetY
                    view.scaleX = 1f
                    view.scaleY = 1f
                    view.alpha = 1f
                    runCatching { wm.updateViewLayout(view, params) }
                }
            })
            start()
        }
    }

    /** 收起动画：缩小淡出，结束后执行 [completion]。 */
    private fun animateOut(completion: () -> Unit) {
        val view = floatingView
        if (view == null) {
            completion()
            return
        }
        view.animate()
            .alpha(0f)
            .scaleX(EXIT_END_SCALE)
            .scaleY(EXIT_END_SCALE)
            .setDuration(EXIT_DURATION_MS)
            .setInterpolator(PathInterpolatorCompat.create(0.4f, 0f, 1f, 1f))
            .withEndAction(completion)
            .start()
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
            // Android 8.0 以下没有 TYPE_APPLICATION_OVERLAY，回退到 TYPE_PHONE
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

    internal fun removeFloatingView() {
        val view = floatingView
        val wm = windowManager
        if (view != null && wm != null) {
            try {
                wm.removeView(view)
            } catch (_: Exception) {}
            view.release(false)
        }
        floatingView = null
        windowManager = null
        isFloating = false
        appContext?.let { FloatingPlayerService.stop(it) }
    }

    fun dismiss(stopPlayback: Boolean = false) {
        removeFloatingView()
        finishDismiss(stopPlayback)
    }

    /**
     * 带收起动画的关闭：先缩小淡出，动画结束再摘窗口与回收会话。
     *
     * 详情页占位层复用它——用户在占位层点"恢复此处播放"时，小窗从原位缩回去，
     * 而不是"啪"一下消失再突然出现画面。[onRemoved] 在窗口真正移除之后才执行，
     * 调用方可以在这时把视频输出接回页面（Surface 这时已经被释放）。
     */
    fun dismissAnimated(onRemoved: () -> Unit = {}) {
        if (floatingView == null) {
            dismiss(stopPlayback = false)
            onRemoved()
            return
        }
        animateOut {
            dismiss(stopPlayback = false)
            onRemoved()
        }
    }

    private fun finishDismiss(stopPlayback: Boolean) {
        isReturningToDetail = false
        val s = currentSession
        if (s != null) {
            s.engine.isFloating = false
        }
        if (stopPlayback && s != null) {
            s.engine.stop()
            FloatingSessionTracker.currentSession = null
        }
        currentSession = null
    }

}

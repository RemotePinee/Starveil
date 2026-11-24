package com.starveil.app.floating

import android.animation.ValueAnimator
import android.content.Context
import android.content.res.Configuration
import android.graphics.Outline
import android.graphics.SurfaceTexture
import android.view.Gravity
import android.view.MotionEvent
import android.view.TextureView
import android.view.View
import android.view.ViewConfiguration
import android.view.ViewOutlineProvider
import android.view.WindowManager
import android.widget.FrameLayout
import android.widget.ImageButton
import android.widget.ImageView
import androidx.media3.common.Player
import com.starveil.app.R
import kotlin.math.abs

/** 悬浮窗交互事件回调。 */
class FloatingPlayerCallbacks(
    val onClose: () -> Unit,
    val onReturn: () -> Unit,
)

/**
 * 方案 B：挂载在 WindowManager 上的全局小窗 View。
 *
 * 具备功能：
 * 1. 包含 TextureView，无缝承载 Media3Player 画面；
 * 2. 具备圆角与阴影；
 * 3. 触摸拖拽、松手贴边；
 * 4. 浮层控制（关闭、播放/暂停、返回页面）。
 */
class FloatingPlayerView(
    context: Context,
    private val session: FloatingSession,
    private val host: FloatingHost,
    private val callbacks: FloatingPlayerCallbacks,
) : FrameLayout(context) {

    /** 窗口句柄与这块 View 的布局参数总是成对使用，收成一个参数免得构造器超限。 */
    private val windowManager: WindowManager get() = host.windowManager
    private val layoutParams: WindowManager.LayoutParams get() = host.layoutParams

    private val touchSlop = ViewConfiguration.get(context).scaledTouchSlop
    private val density = context.resources.displayMetrics.density
    private val btnSize = (density * 32).toInt()
    private val playBtnSize = (density * 44).toInt()
    private val margin = (density * 8).toInt()

    private val textureView = TextureView(context)
    private val controlsOverlay = FrameLayout(context)
    private val playPauseButton = ImageButton(context)

    private var downRawX = 0f
    private var downRawY = 0f
    private var initialX = 0
    private var initialY = 0
    private var isDragging = false

    private val hideControlsTask = Runnable { controlsOverlay.visibility = View.GONE }

    private val playerListener = object : Player.Listener {
        override fun onIsPlayingChanged(isPlaying: Boolean) {
            updatePlayPauseIcon(isPlaying)
        }
    }

    init {
        setupWindowStyle()
        setupTextureView()
        setupControls()
        session.engine.mediaPlayer.addListener(playerListener)
        postDelayed(hideControlsTask, AUTO_HIDE_DELAY_MS)
    }

    override fun onConfigurationChanged(newConfig: Configuration) {
        super.onConfigurationChanged(newConfig)
        post { clampToScreen() }
    }

    private fun setupWindowStyle() {
        setBackgroundResource(android.R.color.black)
        clipToOutline = true
        val cornerRadius = density * 12f
        outlineProvider = object : ViewOutlineProvider() {
            override fun getOutline(view: View, outline: Outline) {
                outline.setRoundRect(0, 0, view.width, view.height, cornerRadius)
            }
        }
    }

    private fun setupTextureView() {
        addView(textureView, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT))
        textureView.surfaceTextureListener = object : TextureView.SurfaceTextureListener {
            override fun onSurfaceTextureAvailable(surface: SurfaceTexture, width: Int, height: Int) {
                session.engine.mediaPlayer.setVideoTextureView(textureView)
            }
            override fun onSurfaceTextureSizeChanged(surface: SurfaceTexture, width: Int, height: Int) {
                // 尺寸变更无需额外处理
            }
            override fun onSurfaceTextureDestroyed(surface: SurfaceTexture): Boolean {
                session.engine.mediaPlayer.clearVideoTextureView(textureView)
                return true
            }
            override fun onSurfaceTextureUpdated(surface: SurfaceTexture) {
                // 帧更新无需额外处理
            }
        }
        if (textureView.isAvailable) {
            session.engine.mediaPlayer.setVideoTextureView(textureView)
        }
    }

    private fun setupControls() {
        controlsOverlay.setBackgroundResource(R.drawable.bg_pip_scrim)
        addView(controlsOverlay, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT))
        setupOverlayButtons()
        setupPlayPauseButton()
    }

    private fun setupOverlayButtons() {
        val pad = (density * 6).toInt()
        val closeBtn = ImageButton(context).apply {
            background = null
            setImageResource(R.drawable.ic_pip_close)
            scaleType = ImageView.ScaleType.CENTER_INSIDE
            setPadding(pad, pad, pad, pad)
            setOnClickListener { callbacks.onClose() }
        }
        val closeParams = LayoutParams(btnSize, btnSize).apply {
            gravity = Gravity.TOP or Gravity.START
            setMargins(margin, margin, 0, 0)
        }
        controlsOverlay.addView(closeBtn, closeParams)

        val returnBtn = ImageButton(context).apply {
            background = null
            setImageResource(R.drawable.ic_pip_expand)
            scaleType = ImageView.ScaleType.CENTER_INSIDE
            setPadding(pad, pad, pad, pad)
            setOnClickListener {
                session.engine.restoreInlineTextureView()
                callbacks.onReturn()
            }
        }
        val returnParams = LayoutParams(btnSize, btnSize).apply {
            gravity = Gravity.TOP or Gravity.END
            setMargins(0, margin, margin, 0)
        }
        controlsOverlay.addView(returnBtn, returnParams)
    }

    private fun setupPlayPauseButton() {
        val playPad = (density * 10).toInt()
        playPauseButton.apply {
            background = null
            scaleType = ImageView.ScaleType.CENTER_INSIDE
            setPadding(playPad, playPad, playPad, playPad)
            updatePlayPauseIcon(session.engine.mediaPlayer.isPlaying)
            setOnClickListener {
                if (session.engine.mediaPlayer.isPlaying) {
                    session.engine.mediaPlayer.pause()
                } else {
                    session.engine.mediaPlayer.play()
                }
            }
        }
        val playParams = LayoutParams(playBtnSize, playBtnSize).apply {
            gravity = Gravity.CENTER
        }
        controlsOverlay.addView(playPauseButton, playParams)
    }

    private fun updatePlayPauseIcon(isPlaying: Boolean) {
        val iconRes = if (isPlaying) R.drawable.ic_pip_pause else R.drawable.ic_pip_play
        playPauseButton.setImageResource(iconRes)
    }

    override fun onTouchEvent(event: MotionEvent): Boolean {
        when (event.action) {
            MotionEvent.ACTION_DOWN -> handleDown(event)
            MotionEvent.ACTION_MOVE -> handleMove(event)
            MotionEvent.ACTION_UP -> handleUp()
        }
        return true
    }

    private fun handleDown(event: MotionEvent) {
        downRawX = event.rawX
        downRawY = event.rawY
        initialX = layoutParams.x
        initialY = layoutParams.y
        isDragging = false
    }

    private fun hasMoved(dx: Float, dy: Float): Boolean =
        abs(dx) > touchSlop || abs(dy) > touchSlop

    private fun handleMove(event: MotionEvent) {
        val dx = event.rawX - downRawX
        val dy = event.rawY - downRawY
        if (!isDragging && hasMoved(dx, dy)) {
            isDragging = true
        }
        if (isDragging) {
            layoutParams.x = (initialX + dx).toInt()
            layoutParams.y = (initialY + dy).toInt()
            windowManager.updateViewLayout(this, layoutParams)
        }
    }

    private fun handleUp() {
        if (!isDragging) {
            toggleControls()
        } else {
            snapToNearestEdge()
        }
    }

    private fun toggleControls() {
        removeCallbacks(hideControlsTask)
        if (controlsOverlay.visibility == View.VISIBLE) {
            controlsOverlay.visibility = View.GONE
        } else {
            controlsOverlay.visibility = View.VISIBLE
            postDelayed(hideControlsTask, AUTO_HIDE_DELAY_MS)
        }
    }

    private fun clampToScreen() {
        val metrics = resources.displayMetrics
        val edgeMargin = (density * 16).toInt()
        val viewWidth = if (width > 0) width else layoutParams.width
        val viewHeight = if (height > 0) height else layoutParams.height
        val maxX = maxOf(edgeMargin, metrics.widthPixels - viewWidth - edgeMargin)
        val maxY = maxOf(edgeMargin, metrics.heightPixels - viewHeight - edgeMargin)
        layoutParams.x = layoutParams.x.coerceIn(edgeMargin, maxX)
        layoutParams.y = layoutParams.y.coerceIn(edgeMargin, maxY)
        try {
            windowManager.updateViewLayout(this, layoutParams)
        } catch (_: Exception) {}
    }

    private fun snapToNearestEdge() {
        val metrics = resources.displayMetrics
        val currentX = layoutParams.x
        val edgeMargin = (density * 16).toInt()
        val viewWidth = if (width > 0) width else layoutParams.width
        val viewHeight = if (height > 0) height else layoutParams.height
        val targetX = if (currentX + viewWidth / 2 < metrics.widthPixels / 2) {
            edgeMargin
        } else {
            maxOf(edgeMargin, metrics.widthPixels - viewWidth - edgeMargin)
        }
        val maxY = maxOf(edgeMargin, metrics.heightPixels - viewHeight - edgeMargin)
        layoutParams.y = layoutParams.y.coerceIn(edgeMargin, maxY)
        val animator = ValueAnimator.ofInt(currentX, targetX).apply {
            duration = SNAP_ANIMATION_MS
            addUpdateListener { va ->
                layoutParams.x = va.animatedValue as Int
                try {
                    windowManager.updateViewLayout(this@FloatingPlayerView, layoutParams)
                } catch (_: Exception) {}
            }
        }
        animator.start()
    }

    fun release(stopPlayback: Boolean = false) {
        removeCallbacks(hideControlsTask)
        session.engine.mediaPlayer.removeListener(playerListener)
        if (stopPlayback) {
            session.engine.mediaPlayer.clearVideoTextureView(textureView)
        }
    }

    private companion object {
        const val AUTO_HIDE_DELAY_MS = 3000L
        const val SNAP_ANIMATION_MS = 180L
    }
}

/**
 * 悬浮窗的窗口句柄 + 布局参数。
 *
 * 两者总是成对出现（改位置要同时用 `updateViewLayout(this, params)`），
 * 分开传只会让 [FloatingPlayerView] 的构造器越过 detekt 的 5 参数上限。
 */
class FloatingHost(
    val windowManager: WindowManager,
    val layoutParams: WindowManager.LayoutParams,
)

package com.starveil.app

import android.app.ActivityManager
import android.app.ActivityOptions
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.res.Configuration
import android.graphics.Rect
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.view.ViewTreeObserver
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.core.splashscreen.SplashScreen
import androidx.core.splashscreen.SplashScreen.Companion.installSplashScreen
import androidx.lifecycle.lifecycleScope
import coil3.SingletonImageLoader
import coil3.request.ImageRequest
import coil3.size.Size
import com.starveil.app.ads.AdSplashGate
import com.starveil.app.floating.FloatingPlayerManager
import com.starveil.app.floating.FloatingSessionTracker
import com.starveil.app.update.PostUpdateNotifier
import com.starveil.feature.assistant.ASSISTANT_ROUTE
import com.starveil.feature.detail.detailRoute
import com.starveil.feature.player.PlayerEngineWarmUp
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withTimeoutOrNull
import java.util.concurrent.atomic.AtomicBoolean

private const val SPLASH_MAX_MS = 2500L
private const val PLAYER_WARMUP_DELAY_MS = 600L
private const val COMPOSE_FALLBACK_MS = 800L
private const val EXTRA_NAVIGATE_ROUTE = "navigate_route"
/** debug 专用深链，release 不解析；见 [routeFromIntent]。 */
private const val DEEP_LINK_SCHEME = "starveil"
private const val DEEP_LINK_ASSISTANT_HOST = "assistant"

class MainActivity : ComponentActivity() {

    private val container by lazy { (application as StarveilApplication).container }
    private val composedReady = AtomicBoolean(false)
    private var wasBackgrounded = false
    /** 播放器画面矩形：小窗起飞/回落动画的锚点，由播放页每次布局变化时上报。 */
    private var playerBounds: Rect? = null
    private var pendingNavRoute by mutableStateOf<String?>(null)
    private val showFloatingPermissionDialog = mutableStateOf(false)

    private val warmUpPlayer = Runnable { PlayerEngineWarmUp.warm(this) }

    override fun onStart() {
        super.onStart()
        if (wasBackgrounded) {
            wasBackgrounded = false
            refreshStartupSilently()
        }
    }

    override fun onResume() {
        super.onResume()
        PostUpdateNotifier.cancel(this)
        container.attachActivity(this)
    }

    override fun onPause() {
        container.detachActivity(this)
        super.onPause()
    }

    override fun onStop() {
        // 只有真正退到后台或被全屏页面遮挡才记为离场，系统权限弹窗/旋转不误触发刷新
        if (!isChangingConfigurations) {
            wasBackgrounded = true
        }
        super.onStop()
    }

    /** 从后台切回前台时静默回源：失败保留已有好配置，成功由 updates 流原地推送到根壳与首页。 */
    private fun refreshStartupSilently() {
        container.startupRepository.invalidate()
        lifecycleScope.launch { container.startupRepository.load() }
    }

    override fun onDestroy() {
        window.decorView.removeCallbacks(warmUpPlayer)
        if (isFinishing) {
            FloatingPlayerManager.dismiss(stopPlayback = true)
        }
        super.onDestroy()
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        val splash = installSplashScreen()
        super.onCreate(savedInstanceState)
        routeFromIntent(intent)?.let { pendingNavRoute = it }
        applyInitialSystemBars()
        val appContainer = (application as StarveilApplication).container.also { holdSplashUntilComposed(splash) }
        setContent {
            MainActivityContent(
                container = appContainer,
                bridge = MainUiBridge(
                    onEnterPip = ::enterPlayerPip,
                    onReportBounds = { rect, _ ->
                        // 只留矩形：小窗动画要的是"从画面位置起飞"，播放状态由引擎自己管
                        playerBounds = rect
                    },
                    showFloatingPermissionDialog = showFloatingPermissionDialog,
                    pendingNavRoute = pendingNavRoute,
                    onClearPendingNavRoute = { pendingNavRoute = null },
                ),
            )
        }
        warmUpPlayerEngineLater()
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        routeFromIntent(intent)?.let { pendingNavRoute = it }
    }

    /**
     * 播放页上报"画面在窗口里的矩形"。
     *
     * 之前这里是系统 PiP 的 sourceRectHint 入口（方案 B 后已废弃）；现在同一个回调
     * 只服务小窗动画：从这块矩形缩放飞出、回来再缩回同一处。
     */
    fun reportPlayerBounds(rect: Rect?) {
        playerBounds = rect
        // 同一份矩形交给小窗管理器当动画锚点：收起缩回这里、展开也从这里飞出去
        FloatingPlayerManager.updateAnchor(rect)
    }

    fun enterPlayerPip() {
        if (!FloatingPlayerManager.checkOverlayPermission(this)) {
            showFloatingPermissionDialog.value = true
            return
        }
        val session = FloatingSessionTracker.currentSession ?: return
        FloatingPlayerManager.show(this, session) { s ->
            val route = detailRoute(s.vodId, s.sourceIndex, s.episodeIndex)
            pendingNavRoute = route
            bringMainActivityToFront(this, route)
        }
    }

    private fun holdSplashUntilComposed(splash: SplashScreen) {
        splash.setKeepOnScreenCondition { !composedReady.get() }
        lifecycleScope.launch { prefetchSplashArt() }
        lifecycleScope.launch {
            delay(COMPOSE_FALLBACK_MS)
            composedReady.set(true)
        }
        window.decorView.viewTreeObserver.addOnPreDrawListener(
            object : ViewTreeObserver.OnPreDrawListener {
                override fun onPreDraw(): Boolean {
                    window.decorView.viewTreeObserver.removeOnPreDrawListener(this)
                    composedReady.set(true)
                    return true
                }
            },
        )
    }

    private suspend fun prefetchSplashArt() {
        val url = AdSplashGate.splash(this)?.imageUrl.orEmpty()
        if (url.isNotBlank()) {
            withTimeoutOrNull(SPLASH_MAX_MS) {
                val request = ImageRequest.Builder(this@MainActivity)
                    .data(url)
                    .size(Size.ORIGINAL)
                    .build()
                SingletonImageLoader.get(this@MainActivity).execute(request)
            }
        }
        AdSplashGate.markSplashArtReady()
    }

    private fun applyInitialSystemBars() {
        applySystemBars(SplashSkinStore.isDark(this, isNightMode()))
    }

    private fun warmUpPlayerEngineLater() {
        window.decorView.postDelayed(warmUpPlayer, PLAYER_WARMUP_DELAY_MS)
    }

    private fun isNightMode(): Boolean =
        resources.configuration.uiMode and Configuration.UI_MODE_NIGHT_MASK ==
            Configuration.UI_MODE_NIGHT_YES

    private fun applySystemBars(darkTheme: Boolean) {
        enableEdgeToEdge(
            statusBarStyle = barStyle(darkTheme),
            navigationBarStyle = barStyle(darkTheme),
        )
    }

    private fun barStyle(darkTheme: Boolean): SystemBarStyle =
        if (darkTheme) {
            SystemBarStyle.dark(android.graphics.Color.TRANSPARENT)
        } else {
            SystemBarStyle.light(
                android.graphics.Color.TRANSPARENT,
                android.graphics.Color.TRANSPARENT,
            )
        }
}

/**
 * 从启动 Intent 取要导航的路由。
 *
 * 常规路径是内部 extra（小窗回到详情）。`starveil://assistant` 是 **debug 专用**深链：
 * 只在 [BuildConfig.DEBUG] 下解析，release 里即使外部构造同名 URI 也不会导航；
 * 对应 intent-filter 也只存在于 `app/src/debug/AndroidManifest.xml`。
 */
private fun routeFromIntent(intent: Intent?): String? =
    intent?.getStringExtra(EXTRA_NAVIGATE_ROUTE)
        ?: if (BuildConfig.DEBUG) assistantDebugRoute(intent?.data) else null

/** `starveil://assistant`：只在 debug 生效的测试入口。 */
private fun assistantDebugRoute(data: Uri?): String? =
    if (data?.scheme == DEEP_LINK_SCHEME && data.host == DEEP_LINK_ASSISTANT_HOST) {
        ASSISTANT_ROUTE
    } else {
        null
    }

internal fun bringMainActivityToFront(context: Context, route: String) {
    val intent = Intent(context, MainActivity::class.java).apply {
        flags = Intent.FLAG_ACTIVITY_NEW_TASK or
            Intent.FLAG_ACTIVITY_SINGLE_TOP or
            Intent.FLAG_ACTIVITY_REORDER_TO_FRONT
        putExtra(EXTRA_NAVIGATE_ROUTE, route)
    }
    val options = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
        // API 34+ 必须显式放行 PendingIntent 后台拉起；API 36 标弃用但 minSdk/低版本仍需此常量
        @Suppress("DEPRECATION")
        ActivityOptions.makeBasic().apply {
            setPendingIntentBackgroundActivityStartMode(ActivityOptions.MODE_BACKGROUND_ACTIVITY_START_ALLOWED)
        }.toBundle()
    } else {
        null
    }
    // requestCode 用路由哈希：复用 0 会和其它 PendingIntent 撞身份，
    // 系统按 (requestCode, Intent 匹配) 认人，撞了就会拿到别人那条。
    val pendingIntent = PendingIntent.getActivity(
        context,
        route.hashCode(),
        intent,
        PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
    )
    try {
        pendingIntent.send(context, 0, null, null, null, null, options)
    } catch (_: Exception) {
        // 部分 ROM 拦截后台起 Activity：退回直接 startActivity 试一次，
        // 仍失败就只保留 moveToFront 那条路（用户已在小窗里，点回来通常能成功）。
        try {
            context.startActivity(intent)
        } catch (_: Exception) {
            // 两条路都被拒：前台已经由下面的 moveToFront 兜底，这里静默
        }
    }
    try {
        (context.getSystemService(Context.ACTIVITY_SERVICE) as? ActivityManager)
            ?.appTasks?.firstOrNull { it.taskInfo?.baseIntent?.component?.packageName == context.packageName }
            ?.moveToFront()
    } catch (_: Exception) {
        // appTasks 需要系统权限，个别 ROM 会抛 SecurityException：拿不到就算了
    }
}

package com.starveil.app.probe

import android.annotation.SuppressLint
import android.content.Context
import android.net.http.SslError
import android.os.Handler
import android.os.Looper
import android.webkit.CookieManager
import android.webkit.RenderProcessGoneDetail
import android.webkit.SslErrorHandler
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebStorage
import android.webkit.WebViewClient
import com.starveil.core.model.ParseHostPolicy
import com.starveil.core.model.ParseRules
import com.starveil.core.model.PlayStream
import com.starveil.core.model.PlaybackMachine
import com.starveil.core.network.ApiClient
import com.starveil.feature.player.LineProbe
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.sync.Semaphore
import kotlinx.coroutines.sync.withPermit
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withContext
import kotlin.coroutines.resume

/**
 * 线路探测：先走纯 HTTP，拿不到再用**受限 WebView** 兜底。
 *
 * 只有一个不受限的 WebView：证书错误放行、
 * 允许 file 访问、允许页面自开窗口、允许混合内容。这里逐条反转，理由见
 * docs/security.md 第 5 节：
 *
 * | 常见配置 | 本实现 |
 * |---|---|
 * | 证书错误放行 | `handler.cancel()`，证书错就放弃该线路 |
 * | 允许 file 访问 | `allowFileAccess = false` / `allowContentAccess = false` |
 * | 混合内容总是放行 | `MIXED_CONTENT_NEVER_ALLOW` |
 * | 允许 JS 开窗口 / 多窗口 | 全部关闭 |
 * | 定位开启 | 关闭 |
 * | 广告 WebView 的 JS 桥 | 不注入任何 JS 接口 |
 *
 * 另外：解析页必须是 https 且非内网（[ParseHostPolicy]），嗅探到的资源地址同样过一遍；
 * WebView 仅在主线程创建，完成或超时后立即 destroy，不常驻、不复用。
 */
class RestrictedWebProbe(
    private val context: Context,
    private val apiClient: ApiClient,
) : LineProbe {

    /**
     * WebView 并发闸门：同一时刻最多 [WEBVIEW_CONCURRENCY] 个。
     *
     * 解析轮次是**同时**探测所有待定线路的（`pending.forEach(::launchProbe)`），
     * 不管的话四条线路就是四个 WebView 各跑一份第三方 JS：内存与 CPU 都会尖峰，
     * 低端机上先崩的往往是主线程。2 是"够快"和"扛得住"的分界：
     * 前两条线路立即开始，后面的等位或直接因为整轮超时被取消。
     *
     * JSON 直取不占这个闸门——它只是一个 HTTP 请求，没有渲染开销。
     */
    private val webViewSlots = Semaphore(WEBVIEW_CONCURRENCY)

    override suspend fun probe(targetIndex: Int, target: String, vodUrl: String, json: Boolean): PlayStream? {
        // 模板不合格（非 http/https、host 为空）时直接放弃该线路
        val requestUrl = apiClient.signedParseUrl(target, vodUrl) ?: return null
        return when {
            // 域名不合格直接放弃该线路，绝不把不可信地址交给 WebView
            !ParseHostPolicy.permits(requestUrl) -> null
            // JSON 接口直接走 HTTP，不必起 WebView；
            // 类型来自后台显式配置（json=true）或 URL 标记（老的 parse2 列表）。
            // JSON 模板能拿到 type/audio，双流只在这条路径上支持。
            json || ParseRules.usesJsonEndpoint(requestUrl) ->
                withContext(Dispatchers.IO) { apiClient.probePlayUrl(target, vodUrl) }

            // WebView 嗅探只能拿到单条地址，没有音轨字段
            else -> webViewSlots.withPermit { sniffOnce(requestUrl) }
        }
    }

    /**
     * 占用一个 WebView 槽位做一次嗅探，退出时清掉第三方页面写下的 cookie / 本地存储。
     *
     * 必须等**所有**在跑的嗅探都结束再清：并发两个探针时，清 cookie 会把另一条
     * 线路正在用的会话一起抹掉（有些解析站靠第一次响应种 cookie 才肯发流）。
     * 用信号量余量判断"有没有人还在用"，比维护第二个计数器更难写错。
     */
    private suspend fun sniffOnce(requestUrl: String): PlayStream? =
        try {
            webViewSlots.withPermit { sniffWithRestrictedWebView(requestUrl) }
                ?.let { ParseRules.normalizeStream(it) }
        } finally {
            /*
             * 清理必须在**释放槽位之后**判断：withPermit 的 finally 里自己还占着一个许可，
             * availablePermits 永远到不了满值，条件就永远不成立。
             * NonCancellable：整轮超时取消时也要把第三方数据清掉，否则这份 cookie 会留到下次。
             */
            withContext(NonCancellable + Dispatchers.Main.immediate) {
                if (webViewSlots.availablePermits == WEBVIEW_CONCURRENCY) clearThirdPartyData()
            }
        }

    // 受限解析 WebView 必须开 JS 才能触发目标页发起真实流地址请求（无 JS 桥、无文件访问、超时即销毁）
    @SuppressLint("SetJavaScriptEnabled")
    private suspend fun sniffWithRestrictedWebView(requestUrl: String): String? =
        withContext(Dispatchers.Main.immediate) {
            suspendCancellableCoroutine { continuation ->
                val handler = Handler(Looper.getMainLooper())
                var webView: WebView? = null

                /**
                 * 收尾：**先销毁 View，再恢复协程**，这个顺序是必须的。
                 *
                 * `resume` 在 `Main.immediate` 下会就地接着跑调用方协程；先 resume 的话，
                 * 调用方已经拿着结果往下走了，`stopLoading()`/`destroy()` 反而排在它之后。
                 * 先销毁再恢复，调用方拿到结果时这个 View 一定已经不存在。
                 *
                 * 本函数只能在主线程执行：嗅探命中、证书错误、超时、取消四条路径
                 * 要么本来就在主线程，要么经 [handler] 投递。
                 */
                fun finish(result: String?) {
                    webView?.let { view ->
                        view.stopLoading()
                        view.destroy()
                    }
                    webView = null
                    handler.removeCallbacksAndMessages(null)
                    if (continuation.isActive) continuation.resume(result)
                }

                val timeout = Runnable { finish(null) }

                val client = object : WebViewClient() {
                    override fun shouldInterceptRequest(
                        view: WebView,
                        request: WebResourceRequest,
                    ): WebResourceResponse? {
                        val candidate = request.url?.toString().orEmpty()
                        if (ParseHostPolicy.permits(candidate) && ParseRules.looksLikePlayUrl(candidate)) {
                            // 这个回调跑在 WebView 的拦截线程，不是 UI 线程：
                            // 这里只投递，stopLoading()/destroy() 一律回主线程执行
                            handler.post { finish(candidate) }
                        }
                        return null
                    }

                    override fun shouldOverrideUrlLoading(
                        view: WebView,
                        request: WebResourceRequest,
                    ): Boolean = !ParseHostPolicy.permits(request.url?.toString())

                    /**
                     * 渲染进程崩了（第三方页面常见：OOM、非法 WebGL）：
                     * 这个 WebView 已经不可能再产生请求，直接按"这条线路没拿到地址"收尾，
                     * 不要让它占着槽位等到整轮超时——那会拖慢其它线路。
                     *
                     * 返回 true 表示"我自己处理了"，否则系统会把整个 App 判为崩溃。
                     */
                    override fun onRenderProcessGone(
                        view: WebView,
                        detail: RenderProcessGoneDetail,
                    ): Boolean {
                        handler.post { finish(null) }
                        return true
                    }

                    override fun onReceivedSslError(
                        view: WebView,
                        sslErrorHandler: SslErrorHandler,
                        error: SslError,
                    ) {
                        // 直接放行证书错误：等于关闭该域名的校验
                        sslErrorHandler.cancel()
                        // 不在 WebView 自己的回调栈里销毁 View，投递到主线程队列尾
                        handler.post { finish(null) }
                    }
                }

                val view = WebView(context)
                webView = view
                view.webViewClient = client
                view.settings.applyRestrictedDefaults()
                // 任何异常都不该把播放页带崩：加载失败交给超时兜底
                runCatching { view.loadUrl(requestUrl) }
                handler.postDelayed(timeout, PlaybackMachine.LINE_TIMEOUT_MS)

                continuation.invokeOnCancellation {
                    handler.removeCallbacksAndMessages(null)
                    // 取消时协程已经不在等结果，finish 只会做完销毁那半件事；
                    // 仍走 finish，保证销毁只有一处、且永远在主线程
                    handler.post { finish(null) }
                }
            }
        }
}

/**
 * 清掉解析站写下的 cookie 与本地存储。
 *
 * 这些是第三方页面的数据，不是我们的会话（App 从不拿 WebView 登录）。
 * 留着等于给每个解析站一个可跨请求复用的追踪标识；探测结束就清，代价是一次 IPC。
 * 只在主线程调用：CookieManager / WebStorage 都要求主线程。
 */
private fun clearThirdPartyData() {
    CookieManager.getInstance().removeAllCookies(null)
    CookieManager.getInstance().flush()
    WebStorage.getInstance().deleteAllData()
}

/**
 * WebView 的受限配置。集中在一处，避免以后有人"顺手"把旧开关加回来。
 *
 * 注意：`javaScriptEnabled` 是必须开的——解析站靠 JS 发流请求，关掉就嗅不到地址；
 * 正因如此，其它能放大风险的开关（文件访问、多窗口、混合内容、证书）必须全部收紧。
 */
private fun WebSettings.applyRestrictedDefaults() {
    javaScriptEnabled = true // security-baseline-allow: 解析站靠 JS 发流请求，见上方说明
    allowFileAccess = false
    allowContentAccess = false
    // 探针没有用户交互：要求手势才能播，等于把"要用户点一下"的解析页全部判死。
    mediaPlaybackRequiresUserGesture = false
    // 播放器常把 token/清晰度存 localStorage；关掉会让一部分页面直接不播。
    // 残留的数据在探测结束时统一清（见 clearThirdPartyData）。
    // 播放器把 token/清晰度存 localStorage，关掉会直接不播；
    // 这些第三方数据在探测结束时统一清（clearThirdPartyData），不向业务侧透出。
    domStorageEnabled = true // security-baseline-allow: 解析播放器依赖本地存储，探测结束即清除
    javaScriptCanOpenWindowsAutomatically = false
    setSupportMultipleWindows(false)
    setGeolocationEnabled(false)
    mixedContentMode = WebSettings.MIXED_CONTENT_NEVER_ALLOW
    cacheMode = WebSettings.LOAD_NO_CACHE
    blockNetworkImage = true
}

/** 同时最多几个嗅探 WebView：见 [RestrictedWebProbe.webViewSlots]。 */
private const val WEBVIEW_CONCURRENCY = 2

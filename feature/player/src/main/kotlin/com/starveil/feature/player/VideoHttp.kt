package com.starveil.feature.player

import android.content.Context
import android.net.Uri
import androidx.media3.common.util.UnstableApi
import androidx.media3.datasource.DataSource
import androidx.media3.datasource.DataSpec
import androidx.media3.datasource.cache.CacheDataSource
import androidx.media3.datasource.cache.CacheKeyFactory
import androidx.media3.datasource.cache.CacheWriter
import androidx.media3.datasource.okhttp.OkHttpDataSource
import java.io.IOException
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.launch
import okhttp3.ConnectionPool
import okhttp3.OkHttpClient
import okhttp3.Request

/**
 * 播放用的 HTTP 层：连接复用 + 分片缓存 + "下一集预取"。
 *
 * 单独成文件有两个原因：
 * 1. `Media3Player` 已经贴着 450 行闸门，播放器不该再背着网络细节；
 * 2. 这套东西（缓存、预取策略）与播放状态机无关，改它不应碰播放逻辑。
 *
 * **缓存只有一层**：Media3 的 [VideoCache]（SimpleCache）。OkHttp 自己的磁盘 Cache
 * 已经去掉——它和 SimpleCache 存的是同一批分片，各存一份白占几十 MB，
 * 而且两套 TTL 各有各的失效时机，出问题要同时怀疑两条链路。
 * 预取也走同一个缓存（[CacheWriter]），起播时 Media3 能直接命中。
 */
internal class VideoHttp(private val context: Context) {

    init {
        // 磁盘缓存要用缓存目录，构造时交一次就够了
        HongguoGateDataSource.appContext = context.applicationContext
    }

    /**
     * 进程内唯一的播放 HTTP 客户端，见 [SharedVideoClient]。
     *
     * 曾经是每个 [VideoHttp] 各建一个：一个播放器 = 一套 Dispatcher 线程池 + 8 条连接的
     * 连接池 + 一份 TLS 会话。而 [release] 只取消预取协程，关不掉这些线程与连接，
     * 于是短剧页每滑一屏就多留一份——native 内存随滑动线性上涨的另一条链路。
     * 客户端本身线程安全，请求头按 Factory 逐次构造，共享不改变任何请求语义。
     */
    private val client: OkHttpClient get() = SharedVideoClient.instance

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private var job: Job? = null

    /**
     * 成功预取过的地址。
     *
     * 写在 IO 协程里、读在调用方线程（页面每次状态变化都会读），加 `@Volatile` 才有可见性。
     */
    @Volatile
    private var primedUrl: String? = null

    /**
     * 预取清单与前几个分片。
     *
     * 同一地址只做一次：页面每次状态变化都会调用。失败静默——预取只是提速，
     * 不该影响播放。但"只做一次"的前提是**真的成功过**：先置位再发起的话，
     * 一次超时会让同一集此后永不预取。
     *
     * 只捕 [IOException]：换集时 `job.cancel()` 抛的 `CancellationException` 必须向上传播，
     * 被吞掉会被当成"这一轮干完了"，也会让结构化并发的取消语义失效。
     */
    fun prefetch(url: String?, headers: Map<String, String>) {
        if (url.isNullOrBlank() || url == primedUrl) return
        // 只预取 HLS：那里 `targets` 是清单里的前两小段，几百 KB 就到顶。
        //
        // 单文件 mp4（短剧、红果都是这种）整条地址就是**整集 20~30MB**：
        // `cacheByWriter` 会把它从头读到尾，等于在播放之外再完整拉一遍流量，而且每一个字节
        // 都要穿过 [HongguoCencDataSource] 解密——那里的 `read` 每次都要再分配一份明文。
        // 播放本身已经挂在 `CacheDataSource` 上，边播边写的是同一份缓存，这条链路纯属重复。
        // 实测它在每次换剧时触发几十 MB 的堆分配，与 OOM 曲线同步。
        if (!isHls(url)) return
        job?.cancel()
        job = scope.launch {
            // 预取只是提速：任何失败（含 URI 解析这类 RuntimeException）都只记一条日志，
            // 绝不能让后台线程把进程带走——首页进播放的闪退就是这么来的。
            // 取消必须穿透：吞掉会被当成"这一轮干完了"，也会让结构化并发失效。
            runCatching { firstSegments(url, headers).forEach { cacheByWriter(it, headers) } }
                .onSuccess { primedUrl = url }
                .onFailure { error ->
                    if (error is CancellationException) throw error
                    PlayerLog.warn { "预取失败（不影响播放）：$url ${error.message}" }
                }
        }
    }

    /**
     * 每集新建一个 Factory（要带该集的请求头），但底层 client、连接池与分片缓存是共享的。
     *
     * 外面套的两层各有分工：
     * - [SplitDataSourceFactory] 先判资源类型：清单走裸上游（不缓存），分片走 [CacheDataSource]；
     * - [CacheDataSource] 查 [VideoCache]，未命中才走网络，边播边写。
     *
     * 顺序不能反。缓存套在外面的后果是清单也被写进 SimpleCache，而 SimpleCache 不看
     * HTTP 头，服务端设的 `Cache-Control: no-store` 对它无效，于是客户端会一直读到
     * 过期的分片签名，表现为"这条线路被源站拒绝了"。
     */
    @androidx.annotation.OptIn(UnstableApi::class)
    fun dataSource(headers: Map<String, String>, userAgent: String?): DataSource.Factory {
        val upstream = OkHttpDataSource.Factory(client).apply {
            userAgent?.let { setUserAgent(it) }
            if (headers.isNotEmpty()) setDefaultRequestProperties(headers)
        }
        // 红果加密片源在这一层解密；没命中的地址原样透传，普通片源零影响。
        // config 由 PlayerViewModel 在开播前写入，默认关闭。
        val cfg = HongguoRuntime.config
        PlayerLog.warn { "dataSource() enabled=${cfg.enabled} patterns=${cfg.patterns}" }
        val gated = DataSource.Factory {
            HongguoGateDataSource(upstream.createDataSource(), cfg, headers, client)
        }
        val cached = CacheDataSource.Factory()
            .setCache(VideoCache.get(context))
            .setUpstreamDataSourceFactory(gated)
            // 键的规则见 [videoCacheKey]：分片按路径取键，query 全部丢弃。
            .setCacheKeyFactory(CacheKeyFactory { spec -> videoCacheKey(spec.uri) })
            // 缓存读坏了就退回网络，不让一个坏分片把整集卡死
            .setFlags(CacheDataSource.FLAG_IGNORE_CACHE_ON_ERROR)

        return SplitDataSourceFactory(
            forSegment = cached,
            forManifest = gated,
        )
    }

    fun release() {
        job?.cancel()
        scope.cancel()
    }

    /** 拉清单并返回前几个分片的绝对地址。 */
    private fun firstSegments(playlistUrl: String, headers: Map<String, String>): List<String> {
        val text = fetch(playlistUrl, headers) ?: return emptyList()
        return segmentsFrom(playlistUrl, text, SEGMENT_PREFETCH)
    }

    /**
     * 把一条地址整个读进 [VideoCache]。
     *
     * 用 [CacheWriter] 而不是直接 GET：它负责分块写入与 span 登记，
     * 起播时 Media3 的 [CacheDataSource] 才命中得了同一份数据。
     * 直接 GET 只是把字节读进内存又丢掉，对缓存没有任何贡献。
     */
    @androidx.annotation.OptIn(UnstableApi::class)
    private fun cacheByWriter(url: String, headers: Map<String, String>) {
        val upstream = OkHttpDataSource.Factory(client).apply {
            if (headers.isNotEmpty()) setDefaultRequestProperties(headers)
        }
        // CacheWriter 要求 CacheDataSource 实体（不是 Factory 建出来的 DataSource 接口），
        // 所以这里直接构造：cache + 上游 + 不跳过缓存 + 不额外挂 sink。
        val source = CacheDataSource(
            VideoCache.get(context),
            upstream.createDataSource(),
            CacheDataSource.FLAG_IGNORE_CACHE_ON_ERROR,
        )
        // 键必须与 Factory 里的 CacheKeyFactory 算出同一个（[videoCacheKey]）：预热写进去的
        // span，起播时 CacheDataSource 才找得到。漏了这句，预热就只是白下一遍。
        val spec = DataSpec.Builder().setUri(Uri.parse(url)).setKey(videoCacheKey(url)).build()
        runCatching { CacheWriter(source, spec, ByteArray(0), null).cache() }
    }

    /** 读一个地址的文本。只用来解析 m3u8 清单，不落缓存。 */
    private fun fetch(url: String, headers: Map<String, String>): String? {
        val request = Request.Builder().url(url).apply {
            headers.forEach { (name, value) -> header(name, value) }
        }.build()
        return runCatching {
            client.newCall(request).execute().use { response -> response.body?.string() }
        }.getOrNull()
    }

    private fun isHls(url: String): Boolean =
        url.substringBefore('?').endsWith(HLS_SUFFIX, ignoreCase = true)

    private companion object {
        const val HLS_SUFFIX = ".m3u8"

        /** 只预取首片：短剧首帧靠它，取多了浪费流量。 */
        const val SEGMENT_PREFETCH = 2
    }
}

/**
 * 播放链路的共享 OkHttp 客户端。
 *
 * 不跟着播放器生命周期走：连接池、Dispatcher 与 TLS 会话都是进程级资源，
 * 以播放器为单位复制一份既吃 native 内存，又让同一部剧的相邻集反复重做握手。
 */
private object SharedVideoClient {
    val instance: OkHttpClient = OkHttpClient.Builder()
        // 连接与读取都给到 15 秒：资源站首包偶尔要十几秒，8 秒会把还能连上的线路判死。
        .connectTimeout(15, TimeUnit.SECONDS)
        .readTimeout(15, TimeUnit.SECONDS)
        // 池子保留 30 秒空闲连接：国内 CDN 边缘节点通常 15~60 秒单方面关闭空闲 keep-alive，
        // 10 分钟保活会让长剧攒满 50 秒停拉后再恢复时频繁撞上已被服务端关掉的僵尸连接。
        .connectionPool(ConnectionPool(8, 30, TimeUnit.SECONDS))
        // 允许连接级失败重试：复用池里遇到服务端刚关闭的半开连接时静默换新连接重发，
        // 避免把 EOF 直接抛给 ExoPlayer 触发退避重缓冲。
        .retryOnConnectionFailure(true)
        .build()
}

/**
 * 清单正文 → 前 [limit] 个分片的绝对地址。
 *
 * 两条防御都是真机事故换来的（首页点进播放闪退）：
 * - **不是 m3u8 就不解析**：上游出错时会回 `{"ok":false,"error":…}` 这种 JSON，
 *   当成清单硬解，第一行就是 JSON，`URI.resolve` 抛 `IllegalArgumentException`，
 *   在 IO 线程上把整个进程带走。
 * - **逐行容错**：单行非法只跳过这一行，一条脏数据不该让整次预取失败。
 *
 * 纯函数，不碰网络，单测直接喂正文。
 */
internal fun segmentsFrom(playlistUrl: String, body: String, limit: Int): List<String> {
    // 不是清单（例如上游回的 JSON 错误体）就没有底址可解析，直接不预取
    val base = if (body.trimStart().startsWith(PLAYLIST_HEADER)) {
        runCatching { java.net.URI(playlistUrl) }.getOrNull()
    } else {
        null
    } ?: return emptyList()
    return body.lineSequence()
        .map(String::trim)
        .filter { it.isNotEmpty() && !it.startsWith("#") }
        .mapNotNull { segment -> runCatching { base.resolve(segment)?.toString() }.getOrNull() }
        .take(limit)
        .toList()
}

/** HLS 清单必须以它开头；没有它就不是清单，不猜。 */
private const val PLAYLIST_HEADER = "#EXTM3U"

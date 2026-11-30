package com.starveil.core.data

import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.stringPreferencesKey
import com.starveil.core.network.ClientEventApi
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.serialization.Serializable
import kotlinx.serialization.builtins.ListSerializer
import kotlinx.serialization.json.Json

/**
 * 客户端埋点上报。
 *
 * 目前只接 `vod_card_click`（助手卡片点击）。约定：
 * - **不阻塞跳转**：页面点卡片先导航，事件进本地队列后台再发；
 * - 成功（204）出队；429 / 5xx / 网络异常保留，下次再试；
 * - 其余 4xx 说明这条事件本身非法（未知事件、越界 position），直接丢弃，避免毒丸堵住队列；
 * - 队列有上限，超了丢最旧的，进程被杀也不至于无限长。
 */
interface ClientEventRepository {

    /** 记一次影片卡点击；[positionIndex] 是结果列表里的 1 起序号。 */
    fun reportVodCardClick(vodId: Int, target: String, positionIndex: Int) = Unit

    /** 主动冲刷队列（测试与冷启动用）；平时由 [reportVodCardClick] 触发。 */
    suspend fun flush() = Unit

    companion object {
        const val TARGET_DETAIL = "detail"
        const val TARGET_PLAY = "play"
        const val PLATFORM_ANDROID = "android"
    }
}

/**
 * 默认实现：DataStore 里存一个 JSON 数组当离线队列。
 *
 * 用 DataStore 而不是内存队列：弱网/进程被杀时事件不能丢光；它和搜索历史共用会话
 * 那个 `Preferences` 文件，登出清会话时顺手清队列——埋点没有账号归属，清掉没有副作用。
 */
class DefaultClientEventRepository(
    private val api: ClientEventApi,
    private val dataStore: DataStore<Preferences>,
    private val platform: String = ClientEventRepository.PLATFORM_ANDROID,
    /** 队列写盘与冲刷的作用域；生产是进程级 IO，测试注入测试调度器。 */
    private val scope: CoroutineScope = CoroutineScope(SupervisorJob() + Dispatchers.IO),
    private val ioDispatcher: CoroutineDispatcher = Dispatchers.IO,
) : ClientEventRepository {

    private val json = Json {
        ignoreUnknownKeys = true
        encodeDefaults = true
        explicitNulls = false
    }

    /** 队列与内存副本的互斥；[flushLock] 另外保证同一时刻只有一条冲刷链。 */
    private val lock = Mutex()
    private val flushLock = Mutex()

    @Volatile
    private var queue: List<PendingEvent>? = null

    override fun reportVodCardClick(vodId: Int, target: String, positionIndex: Int) {
        if (vodId <= 0 || positionIndex <= 0) return
        val event = PendingEvent(
            event = EVENT_VOD_CARD_CLICK,
            vodId = vodId,
            target = target,
            position = "$POSITION_PREFIX$positionIndex",
            platform = platform,
        )
        scope.launch {
            lock.withLock {
                val current = loadLocked()
                queue = (current + event).takeLast(QUEUE_LIMIT)
                persistLocked()
            }
            flush()
        }
    }

    override suspend fun flush() {
        // 已有一条在冲就让它跑完：新事件留在队列里，下一轮自然会被带走
        if (!flushLock.tryLock()) return
        try {
            withContext(ioDispatcher) { drain() }
        } finally {
            flushLock.unlock()
        }
    }

    private suspend fun drain() {
        while (true) {
            val head = lock.withLock { loadLocked().firstOrNull() } ?: return
            val outcome = runCatching { api.report(head.toFields()) }.toOutcome()
            if (outcome == Outcome.RETRY) return
            lock.withLock {
                val current = loadLocked()
                if (current.isNotEmpty()) {
                    queue = current.drop(1)
                    persistLocked()
                }
            }
        }
    }

    private suspend fun loadLocked(): List<PendingEvent> {
        queue?.let { return it }
        val stored = runCatching { dataStore.data.first()[QUEUE_KEY] }.getOrNull()
        val decoded = stored
            ?.let { runCatching { json.decodeFromString(SERIALIZER, it) }.getOrNull() }
            .orEmpty()
        queue = decoded
        return decoded
    }

    private suspend fun persistLocked() {
        val payload = runCatching { json.encodeToString(SERIALIZER, queue.orEmpty()) }.getOrNull() ?: return
        runCatching { dataStore.edit { it[QUEUE_KEY] = payload } }
    }

    private fun PendingEvent.toFields(): Map<String, String> = mapOf(
        "event" to event,
        "vod_id" to vodId.toString(),
        "target" to target,
        "position" to position,
        "platform" to platform,
    )

    private enum class Outcome { DONE, DROP, RETRY }

    /** 2xx 出队；429/5xx/网络异常保留；其余 4xx 丢弃。 */
    private fun kotlin.Result<retrofit2.Response<Unit>>.toOutcome(): Outcome = when {
        isSuccess -> {
            val response = getOrNull()
            when {
                response == null -> Outcome.RETRY
                response.isSuccessful -> Outcome.DONE
                response.code() == HTTP_TOO_MANY_REQUESTS -> Outcome.RETRY
                response.code() >= HTTP_SERVER_ERROR -> Outcome.RETRY
                else -> Outcome.DROP
            }
        }
        // 超时、断网、DNS 都是 IOException：留到下次
        else -> Outcome.RETRY
    }

    private companion object {
        const val EVENT_VOD_CARD_CLICK = "vod_card_click"
        const val POSITION_PREFIX = "assistant:"
        const val QUEUE_LIMIT = 50
        const val HTTP_TOO_MANY_REQUESTS = 429
        const val HTTP_SERVER_ERROR = 500
        val QUEUE_KEY = stringPreferencesKey("client_event_queue")
        val SERIALIZER = ListSerializer(PendingEvent.serializer())
    }
}

/** 待发事件；字段与 `POST v1.client/event` 的表单一一对应。 */
@Serializable
private data class PendingEvent(
    val event: String,
    val vodId: Int,
    val target: String,
    val position: String,
    val platform: String,
)

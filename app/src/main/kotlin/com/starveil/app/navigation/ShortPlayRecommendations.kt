package com.starveil.app.navigation

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import com.starveil.app.AppContainer
import com.starveil.core.common.AppError
import com.starveil.core.common.AppResult
import com.starveil.core.common.map
import com.starveil.core.model.Session
import com.starveil.core.model.StartupConfig
import com.starveil.core.model.Vod
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import java.util.concurrent.ConcurrentHashMap

internal data class ShortPlayRecommendations(
    val items: List<Vod> = emptyList(),
    val loading: Boolean = false,
    val error: String? = null,
    /** 幂等预载/打开兜底：已有结果时直接跳过，不重复发请求也不闪转圈。 */
    val ensureLoaded: () -> Unit = {},
    /** 显式重试：用于失败态点击「重新加载」。 */
    val reload: () -> Unit = {},
)

/**
 * 短剧相关推荐的按分类内存缓存（挂在 [AppContainer] 实例上，无全局静态可变状态）。
 *
 * 按 `(sessionUserId, queryTypeId)` 存原始短剧列表，读取时动态剔除当前正在播放的 `vodId`：
 * 同分类下切下一部短剧也能首帧 0ms 命中缓存，不发重复请求。
 */
internal class ShortPlayRecommendationCache {
    private data class CacheKey(val userId: String?, val typeId: Int)

    private val entries = ConcurrentHashMap<CacheKey, List<Vod>>()

    fun get(session: Session?, typeId: Int, excludeVodId: Int): List<Vod>? =
        entries[CacheKey(session?.userId, typeId)]?.filter { it.id != excludeVodId }

    fun put(session: Session?, typeId: Int, items: List<Vod>) {
        if (items.isEmpty()) return
        if (entries.size >= MAX_CACHE_ENTRIES) entries.clear()
        entries[CacheKey(session?.userId, typeId)] = items
    }

    private companion object {
        private const val MAX_CACHE_ENTRIES = 32
    }
}

@Composable
internal fun rememberShortPlayRecommendations(
    container: AppContainer,
    vodId: Int,
    typeId: Int,
    prefetch: Boolean,
): ShortPlayRecommendations {
    val session by container.session.collectAsState()
    // 合并后台全部短剧分类（含 shortplay_categories 子分类与 shortplay_tabs），
    // 避免影片落在子分类（如「现言」）时因只查了 shortplay_types 而被误判不在短剧配置中。
    val typeIds = shortPlayRecommendationTypeIds(container.startupRepository.cached())
    val queryTypeId = resolveRecommendationTypeId(typeId, typeIds)
    return key(container, vodId, queryTypeId, session, typeIds) {
        val scope = rememberCoroutineScope()
        val cached = remember(container, session, queryTypeId, vodId) {
            queryTypeId?.let { container.shortPlayRecommendationCache.get(session, it, vodId) }
        }
        val loader = remember {
            ShortPlayRecommendationLoader(
                container = container,
                session = session,
                scope = scope,
                initialItems = cached.orEmpty(),
            ) {
                container.fetchShortPlayRecommendations(vodId, queryTypeId, typeIds, session)
            }
        }
        // 剧集落页播放时在后台静默预载，不等用户点开选集或最后一集相关推荐才加载。
        LaunchedEffect(loader, prefetch, queryTypeId) {
            if (prefetch && queryTypeId != null) loader.ensureLoaded()
        }
        loader.state.copy(
            ensureLoaded = { loader.ensureLoaded() },
            reload = { loader.reload() },
        )
    }
}

/** 汇总后台配置的全部短剧分类 id（父分类 + 子分类 + 顶部 tab），供推荐校验与过滤共用。 */
internal fun shortPlayRecommendationTypeIds(startup: StartupConfig?): Set<Int> {
    if (startup == null) return emptySet()
    return buildSet {
        startup.shortplayTypeIds.forEach { if (it > 0) add(it) }
        startup.shortplayTabs.forEach { if (it.id > 0) add(it.id) }
    }
}

/** 确定推荐请求使用的分类 id：优先当前剧分类，未配置时回落到后台首个短剧分类。 */
internal fun resolveRecommendationTypeId(typeId: Int, configuredIds: Set<Int>): Int? {
    val allowed = configuredIds.isEmpty() || typeId in configuredIds
    return when {
        typeId > 0 && allowed -> typeId
        configuredIds.isNotEmpty() -> configuredIds.first()
        else -> null
    }
}

private class ShortPlayRecommendationLoader(
    private val container: AppContainer,
    private val session: Session?,
    private val scope: CoroutineScope,
    initialItems: List<Vod> = emptyList(),
    private val request: suspend () -> AppResult<List<Vod>>,
) {
    var state by mutableStateOf(ShortPlayRecommendations(items = initialItems))
        private set

    fun ensureLoaded() {
        if (state.items.isNotEmpty()) return
        fetch()
    }

    fun reload() {
        fetch()
    }

    private fun fetch() {
        if (state.loading || !scope.isActive) return
        if (!container.isRecommendationSession(session)) return
        // 已有内容时不亮 loading，避免顶部插出转圈把已展示的海报往下顶。
        state = state.copy(loading = state.items.isEmpty(), error = null)
        scope.launch {
            try {
                when (val result = recommendationRequest(container, session, request)) {
                    is AppResult.Success -> state = state.copy(items = result.value, error = null)
                    is AppResult.Failure -> state = state.copy(error = result.error.recommendationMessage())
                }
            } finally {
                state = state.copy(loading = false)
            }
        }
    }
}

private suspend fun AppContainer.fetchShortPlayRecommendations(
    vodId: Int,
    queryTypeId: Int?,
    typeIds: Set<Int>,
    session: Session?,
): AppResult<List<Vod>> {
    if (queryTypeId == null) {
        return AppResult.Failure(AppError.Business(0, "暂无可推荐的短剧分类"))
    }
    val configured = recommendationRequest(this, session) { vodRepository.guessByType(queryTypeId) }
    val candidates = when (configured) {
        is AppResult.Failure -> configured
        is AppResult.Success -> if (configured.value.items.isNotEmpty()) {
            AppResult.Success(configured.value.items)
        } else {
            recommendationRequest(this, session) {
                vodRepository.list(type = queryTypeId, page = 1, limit = 20)
            // 沿用分类自动切片；小分类不足一片时保留候选，避免把已有的其它短剧全部丢空。
            }.map { items -> items.drop(6).ifEmpty { items } }
        }
    }
    return candidates.map { items ->
        val filtered = items.filter { vod -> vod.matchesShortPlayTypes(typeIds) }.distinctBy { it.id }
        shortPlayRecommendationCache.put(session, queryTypeId, filtered)
        filtered.filter { it.id != vodId }
    }
}

private fun Vod.matchesShortPlayTypes(typeIds: Set<Int>): Boolean =
    typeIds.isEmpty() || typeId in typeIds

private fun AppContainer.isRecommendationSession(session: Session?): Boolean =
    this.session.value == session && sessionSnapshot() == session

private fun ensureRecommendationSession(container: AppContainer, session: Session?) {
    if (!container.isRecommendationSession(session)) throw CancellationException("短剧推荐会话已变化")
}

private suspend fun <T> recommendationRequest(
    container: AppContainer,
    session: Session?,
    call: suspend () -> AppResult<T>,
): AppResult<T> {
    currentCoroutineContext().ensureActive()
    ensureRecommendationSession(container, session)
    val result = runCatching { call() }.getOrElse { error ->
        if (error is CancellationException) throw error
        AppResult.Failure(AppError.Unknown(error))
    }
    currentCoroutineContext().ensureActive()
    ensureRecommendationSession(container, session)
    return result
}

private fun AppError.recommendationMessage(): String = when (this) {
    is AppError.Business -> message.ifBlank { "推荐加载失败，请重试" }
    is AppError.Network -> "网络异常，请稍后重试"
    is AppError.Http -> "服务异常（$code），请稍后重试"
    is AppError.Serialization -> "推荐数据解析失败，请重试"
    is AppError.Unknown -> "推荐加载失败，请稍后重试"
}

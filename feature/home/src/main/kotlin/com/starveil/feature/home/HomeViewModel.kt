package com.starveil.feature.home

import androidx.lifecycle.ViewModel
import androidx.lifecycle.ViewModelProvider
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import com.starveil.core.common.AppError
import com.starveil.core.common.AppResult
import com.starveil.core.data.ContinueWatchingRepository
import com.starveil.core.data.HomeSnapshotStore
import com.starveil.core.data.LiveRepository
import com.starveil.core.data.StartupRepository
import com.starveil.core.data.TopicRepository
import com.starveil.core.data.VodRepository
import com.starveil.core.model.HomeSpotlight
import com.starveil.core.model.HomeVariant
import com.starveil.core.model.StartupConfig
import com.starveil.core.model.Vod
import kotlinx.coroutines.Job
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.filterNotNull
import kotlinx.coroutines.flow.receiveAsFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/**
 * 首页状态持有者。只调仓库，不发 HTTP（AGENTS.md 第 3 节）。
 *
 * 加载顺序：先取启动配置（决定皮肤与列数）再取列表；启动配置拿不到就降级成默认皮肤，不阻断首页。
 */
class HomeViewModel(
    private val repository: VodRepository,
    private val startupRepository: StartupRepository,
    private val continueWatchingRepository: ContinueWatchingRepository,
    /** 专题列表；默认空实现，其它入口构造本 VM 时不必提供。 */
    private val topicRepository: TopicRepository = EmptyTopicRepository,
    // 直播列表；同上。
    private val liveRepository: LiveRepository = EmptyLiveRepository,
    private val snapshot: HomeSnapshotStore? = repository.homeSnapshot(),
    /** 首页第一个 Content 落地时回调：系统启动屏靠它放行，只表示首页。 */
    private val onReady: () -> Unit = {},
    /** 首屏封面预解：启动屏等这一页连图带数据都在才放行。 */
    private val warmFirstPage: suspend (List<String>) -> Unit = {},
) : ViewModel() {

    private val cachedStartup: StartupConfig? = startupRepository.cached()
    private val _state = MutableStateFlow(homeInitialState(snapshot, cachedStartup))
    val state: StateFlow<HomeUiState> = _state.asStateFlow()
    private val _messages = Channel<String>(Channel.BUFFERED)
    /** 一次性提示（下拉刷新失败等），页面用 Snackbar 展示；不进 [state]，旋转屏幕不会重弹。 */
    val messages: Flow<String> = _messages.receiveAsFlow()

    private var draft = HomeDraft.initial(cachedStartup)
    private var layoutLoaded = false
    private val castFeatured = HomeFeaturedState()
    private val coverWarmup = HomeCoverWarmup()
    /** 待预热的封面 URL；真正下载在页面层（[PrefetchHomeCovers]），这里只负责排队。 */
    val warmCovers: StateFlow<List<String>> = coverWarmup.urls
    private val spotlights = HomeSpotlightCache(viewModelScope, repository, coverWarmup::add)
    private val feedCache = HomeFeedCache(viewModelScope, coverWarmup::add) { typeId ->
        repository.list(type = typeId)
    }
    private val categoryLoader = HomeCategoryLoader(feedCache, spotlights, repository)
    private var itemsJob: Job? = null
    private val firstPage = FirstPageReady(warmFirstPage, onReady)

    init {
        viewModelScope.launch { startupRepository.updates.filterNotNull().collect(::applyStartup) }
        load(refreshing = false)
    }

    fun refresh() = load(refreshing = true)

    /** 错误态重试走 refreshing=false，先把状态打回 Loading 出骨架，请求仍由 [load] 收敛。 */
    fun retry() = load(refreshing = false)

    /** 切 Tab：命中完整缓存就同步切，否则整块进切换态，三份数据取齐后一次性提交。 */
    fun selectType(typeId: Int) {
        if (typeId == draft.selectedTypeId) return
        draft = draft.copy(selectedTypeId = typeId)
        when (val current = _state.value) {
            is HomeUiState.Content -> switchTo(current, typeId)
            else -> load(refreshing = false)
        }
    }

    private fun switchTo(current: HomeUiState.Content, typeId: Int) {
        itemsJob?.cancel()
        val cached = feedCache.cached(typeId)
        val spots = spotlights[typeId]
        if (cached != null && spots != null) {
            draft = draft.copy(hot = spots.first, guess = spots.second)
            castFeatured.restore(typeId)
            _state.value = contentOf(cached)
                .withKeptBanners(categoryLoader.cachedBanners(typeId), current.banners)
        } else {
            _state.value = current.copy(
                selectedTypeId = typeId,
                items = emptyList(),
                hot = HomeSpotlight(),
                guess = HomeSpotlight(),
                isSwitching = true,
            )
        }
        itemsJob = viewModelScope.launch { loadCategory(typeId) }
    }

    private fun load(refreshing: Boolean) {
        if (refreshing) {
            _state.update { current ->
                if (current is HomeUiState.Content) current.copy(isRefreshing = true) else current
            }
        } else if (_state.value !is HomeUiState.Content) {
            _state.value = HomeUiState.Loading()
        }

        viewModelScope.launch {
            if (!layoutLoaded) {
                loadLayout()
                _state.update { current -> current.withLayout(draft.layout) }
                draft = draft.copy(types = repository.homePrimaryTypes())
                loadContent()
                layoutLoaded = true
            } else if (refreshing) {
                (startupRepository.load() as? AppResult.Success)?.let { applyStartup(it.value) }
                loadContent()
            }
            val typeId = draft.selectedTypeId
            val listResult = feedCache.load(typeId)
            if (listResult is AppResult.Success) applyList(typeId, listResult.value)
            else if (listResult is AppResult.Failure) applyListFailure(typeId, listResult.error.toMessage())
            prefetchRest()
        }
    }

    private fun prefetchRest() {
        val others = draft.types.map { it.id }.filter { it != draft.selectedTypeId }
        feedCache.prefetch(others)
        spotlights.prefetch(others)
    }

    private suspend fun loadLayout() {
        draft = when (val result = startupRepository.load()) {
            is AppResult.Success -> draft.withStartup(result.value)
            is AppResult.Failure -> draft.withDefaultLayout()
        }
        snapshot?.saveLayout(draft.layout.variant, draft.layout.columns)
    }

    private fun applyStartup(config: StartupConfig) {
        val previous = draft.layout
        draft = draft.withStartup(config)
        snapshot?.saveLayout(draft.layout.variant, draft.layout.columns)
        if (draft.layout == previous) return
        _state.update { it.withLayout(draft.layout) }
        if (layoutLoaded && draft.layout.modulesChangedFrom(previous)) {
            viewModelScope.launch { refreshOptionalModules() }
        }
    }

    private suspend fun loadContent() {
        categoryLoader.rememberBanners(0, (repository.banners(0) as? AppResult.Success)?.value.orEmpty())
        castFeatured.setGlobal((repository.featured() as? AppResult.Success)?.value ?: HomeSpotlight())
        coverWarmup.add(castFeatured.current.items)
        val hot = (repository.hot() as? AppResult.Success)?.value ?: HomeSpotlight()
        val guess = (repository.guess() as? AppResult.Success)?.value ?: HomeSpotlight()
        spotlights[0] = hot to guess
        draft = draft.copy(
            blocks = (repository.blocks() as? AppResult.Success)?.value.orEmpty(),
            links = (repository.links() as? AppResult.Success)?.value.orEmpty(),
            hot = hot,
            guess = guess,
        )
        refreshOptionalModules()
    }

    private suspend fun refreshOptionalModules() {
        val modules = draft.layout.modules
        draft = draft.copy(
            pushCount = repository.homePushCount(draft.layout.pushEnabled),
            topics = topicRepository.homeTopics(modules),
            lives = liveRepository.homeLives(modules),
            continueWatching = continueWatchingRepository.homeContinueWatching(modules),
        )
        _state.update { it.withOptionalModules(draft) }
    }

    private fun applyListFailure(typeId: Int, message: String) {
        if (typeId != draft.selectedTypeId) return
        val refreshing = (_state.value as? HomeUiState.Content)?.isRefreshing == true
        _state.update { it.withItemsFailure(message) }
        if (refreshing) _messages.trySend(REFRESH_FAILED_MESSAGE)
        if (_state.value !is HomeUiState.Loading) onReady()
    }

    private suspend fun loadCategory(typeId: Int) {
        val category = categoryLoader.snapshot(typeId)
        if (typeId != draft.selectedTypeId) return
        draft = draft.withCategory(category)
        castFeatured.apply(typeId, category.hero)
        when (val list = category.list) {
            is AppResult.Success ->
                _state.value = contentOf(list.value).copy(isSwitching = false, isRefreshing = false)

            is AppResult.Failure -> _state.update { it.withItemsFailure(list.error.toMessage()) }
        }
        if (_state.value !is HomeUiState.Loading) onReady()
    }

    private fun applyList(typeId: Int, list: List<Vod>) {
        if (typeId != draft.selectedTypeId) return
        val previous = _state.value as? HomeUiState.Content
        _state.value = when {
            previous != null -> contentOf(list).copy(
                isSwitching = false,
                isRefreshing = false,
                hot = previous.hot,
                guess = previous.guess,
            )

            list.isEmpty() -> draft.toEmpty("该分类暂无内容")
            else -> contentOf(list)
        }
        if (_state.value !is HomeUiState.Loading) firstPage.signal(viewModelScope, list)
    }

    private fun contentOf(items: List<Vod>): HomeUiState.Content = draft.toContent(
        items = items,
        banners = categoryLoader.cachedBanners(draft.selectedTypeId),
        featured = castFeatured.current,
    )
}

/** 分类切换：列表与两个卡片位并发取，全到齐才提交一次，避免半成品。 */
fun homeViewModelFactory(
    repository: VodRepository,
    startupRepository: StartupRepository,
    continueWatchingRepository: ContinueWatchingRepository,
    topicRepository: TopicRepository = EmptyTopicRepository,
    liveRepository: LiveRepository = EmptyLiveRepository,
    onReady: () -> Unit = {},
    warmFirstPage: suspend (List<String>) -> Unit = {},
): ViewModelProvider.Factory = viewModelFactory {
    initializer {
        HomeViewModel(
            repository = repository,
            startupRepository = startupRepository,
            continueWatchingRepository = continueWatchingRepository,
            topicRepository = topicRepository,
            liveRepository = liveRepository,
            onReady = onReady,
            warmFirstPage = warmFirstPage,
        )
    }
}

/** 错误文案收敛在一处，避免每个页面各写一套。 */
internal fun AppError.toMessage(): String = when (this) {
    is AppError.Network -> "网络连接失败，请检查网络后重试"
    is AppError.Http -> "服务异常（$code）"
    is AppError.Business -> message.ifBlank { "请求被拒绝" }
    is AppError.Serialization -> "数据解析失败"
    is AppError.Unknown -> "未知错误"
}

/** 首帧状态：有快照就直接铺成 Content，没有才走 Loading 骨架。 */
private fun homeInitialState(snapshot: HomeSnapshotStore?, cachedStartup: StartupConfig?): HomeUiState {
    val cached = snapshot?.takeIf { it.hasContent() }
        ?: return HomeUiState.Loading(modules = cachedStartup.moduleOrder())
    return HomeUiState.Content(
        items = cached.items(),
        variant = cached.variant() ?: HomeVariant.CARD_GRID_C,
        columns = cached.columns().takeIf { it > 0 } ?: StartupConfig.DEFAULT_HOME_COLUMNS,
        types = cached.types(),
        selectedTypeId = 0,
        banners = cached.banners(),
        blocks = cached.blocks(),
        links = cached.links(),
        modules = cachedStartup.moduleOrder(),
        continueWatching = emptyList(),
        hot = cached.hot() ?: HomeSpotlight(),
        guess = cached.guess() ?: HomeSpotlight(),
        pushCount = 0,
        pushEnabled = cachedStartup?.pushEnabled ?: false,
        searchHot = cachedStartup?.searchHot ?: emptyList(),
    )
}

/** 下拉刷新失败：内容保持上一帧，只提示这一次。 */
private const val REFRESH_FAILED_MESSAGE = "刷新失败，已显示上次内容"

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
import com.starveil.core.model.ContinueWatching
import com.starveil.core.model.HomeBanner
import com.starveil.core.model.HomeBlock
import com.starveil.core.model.HomeLink
import com.starveil.core.model.HomeModule
import com.starveil.core.model.HomeSpotlight
import com.starveil.core.model.HomeVariant
import com.starveil.core.model.LiveChannel
import com.starveil.core.model.SkinId
import com.starveil.core.model.Skins
import com.starveil.core.model.StartupConfig
import com.starveil.core.model.Topic
import com.starveil.core.model.VodType
import com.starveil.core.model.Vod
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.receiveAsFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.withTimeoutOrNull

/**
 * 首页状态持有者。只调仓库，不发 HTTP（AGENTS.md 第 3 节）。
 *
 * 加载顺序：先取启动配置（决定皮肤与列数）再取列表；启动配置拿不到就降级成默认皮肤，不阻断首页。
 */
@Suppress("LargeClass")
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

    // 启动配置已预取过：首帧骨架直接用缓存的模块顺序，避免进来后重排（快捷入口、热度榜"晚一步出现"）
    private val cachedStartup: StartupConfig? = startupRepository.cached()
    private val _state = MutableStateFlow(homeInitialState(snapshot, cachedStartup))
    val state: StateFlow<HomeUiState> = _state.asStateFlow()
    private val _messages = Channel<String>(Channel.BUFFERED)
    /** 一次性提示（下拉刷新失败等），页面用 Snackbar 展示；不进 [state]，旋转屏幕不会重弹。 */
    val messages: Flow<String> = _messages.receiveAsFlow()
    private var variant: HomeVariant = HomeVariant.CARD_GRID_C
    private var columns: Int = StartupConfig.DEFAULT_HOME_COLUMNS
    private var types: List<VodType> = emptyList()
    private var selectedTypeId: Int = 0
    private var layoutLoaded = false
    private var blocks: List<HomeBlock> = emptyList()
    private var links: List<HomeLink> = emptyList()
    private val castFeatured = HomeFeaturedState()
    private var hot: HomeSpotlight = HomeSpotlight()
    private var guess: HomeSpotlight = HomeSpotlight()
    /** 封面预热队列：分类数据和卡片位一落地就把海报排进去，切 Tab 时不用再从网络取。 */
    private val coverWarmup = HomeCoverWarmup()

    /** 待预热的封面 URL；真正下载在页面层（[PrefetchHomeCovers]），这里只负责排队。 */
    val warmCovers: StateFlow<List<String>> = coverWarmup.urls

    /** 分类 → (热度榜, 猜你喜欢)；每分类只请求一次，切回直接用。 */
    private val spotlights = HomeSpotlightCache(viewModelScope, repository, coverWarmup::add)
    /** 列表缓存：预热、在飞去重、切分类时瞬间取用。 */
    private val feedCache = HomeFeedCache(viewModelScope, coverWarmup::add) { typeId ->
        repository.list(type = typeId)
    }
    /** 切分类的并发取数（列表 + 两个卡片位 + 编辑精选）。 */
    private val categoryLoader = HomeCategoryLoader(feedCache, spotlights, repository)
    /** 等当前分类结果的句柄：切换时取消的是"等待"，在飞的请求留给缓存用。 */
    private var itemsJob: Job? = null
    private var topics: List<Topic> = emptyList()
    private var lives: List<LiveChannel> = emptyList()
    private var pushCount: Int = 0
    private var pushEnabled: Boolean = false
    private var searchHot: List<String> = emptyList()
    private var modules: List<HomeModule> = cachedStartup.moduleOrder()
    private var continueWatching: List<ContinueWatching> = emptyList()

    /** 首屏的放行信号：数据落地 + 封面解好才回调一次。 */
    private val firstPage = FirstPageReady(warmFirstPage, onReady)

    init {
        load(refreshing = false)
    }

    /** 当前生效的布局配置，写回状态时一次性传过去。 */
    private fun homeLayout() = HomeLayout(
        variant = variant,
        columns = columns,
        modules = modules,
        searchHot = searchHot,
        pushEnabled = pushEnabled,
    )

    fun refresh() = load(refreshing = true)

    /**
     * 错误态的重试，与 [refresh] 分开。
     *
     * `refresh()` 走 refreshing=true：只在当前是 Content 时置 isRefreshing，
     * 错误态下什么都不会变——用户点「重试」看不到任何反应，只能反复点，
     * 每点一次还并发起一份新请求。这里走 refreshing=false：非 Content 时先把
     * 状态打回 Loading，骨架立刻出来，请求也由 [load] 自己的 job 收敛。
     */
    fun retry() = load(refreshing = false)

    /** 切 Tab：命中完整缓存就同步切，否则整块进切换态，三份数据取齐后一次性提交。 */
    fun selectType(typeId: Int) {
        if (typeId == selectedTypeId) return
        selectedTypeId = typeId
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
            hot = spots.first; guess = spots.second
            castFeatured.restore(typeId)
            _state.value = contentOf(cached)
                .withKeptBanners(categoryLoader.cachedBanners(typeId), current.banners)
            itemsJob = viewModelScope.launch { loadCategory(typeId) }
        } else {
            // 缺数据：整块进切换态（等高占位），别把上一个分类的榜留在屏上
            _state.value = current.copy(
                selectedTypeId = typeId,
                items = emptyList(),
                hot = HomeSpotlight(),
                guess = HomeSpotlight(),
                isSwitching = true,
            )
            itemsJob = viewModelScope.launch { loadCategory(typeId) }
        }
    }

    private fun load(refreshing: Boolean) {
        if (refreshing) {
            _state.update { current ->
                if (current is HomeUiState.Content) current.copy(isRefreshing = true) else current
            }
        } else if (_state.value !is HomeUiState.Content) {
            // 已经有快照铺出来的 Content 时不要打回 Loading：那等于把刚显示的首页又换成转圈
            _state.value = HomeUiState.Loading()
        }

        viewModelScope.launch {
            if (!layoutLoaded) {
                loadLayout()
                // 配置（列数 / 皮肤 / 模块 / 热词）刚更新过，要写回已经铺出来的 Content。
                // 少了这一步，网络回来的新配置只落在成员变量和快照文件里，界面继续用快照里的
                // 旧值，必须再冷启动一次才看到变化——表现就是"后台改完要杀两次"。
                _state.update { current -> current.withLayout(homeLayout()) }
                types = repository.homePrimaryTypes()
                loadContent()
                layoutLoaded = true
            } else if (refreshing) {
                loadContent()
            }
            // 列表单独一步：布局与卡片位失败不影响它，反之亦然（内联自原来的 loadItems）
            val listResult = feedCache.load(selectedTypeId)
            if (listResult is AppResult.Success) applyList(selectedTypeId, listResult.value)
            else if (listResult is AppResult.Failure) applyListFailure(selectedTypeId, listResult.error.toMessage())
            // 首屏已经铺出来了才预热其它分类：这一步不参与首屏，慢一点也没关系
            prefetchRest()
        }
    }

    /** 预热其余分类：列表 + 两个卡片位，切 Tab 直接命中缓存，不用每次闪骨架。 */
    private fun prefetchRest() {
        val others = types.map { it.id }.filter { it != selectedTypeId }
        feedCache.prefetch(others)
        spotlights.prefetch(others)
    }

    /** 启动配置失败时保持默认皮肤，不把错误抛给 UI。 */
    private suspend fun loadLayout() {
        when (val result = startupRepository.load()) {
            is AppResult.Success -> {
                variant = Skins.home(result.value.skin.skin)
                columns = result.value.homeCardColumns
                modules = result.value.homeModules.ifEmpty { HomeModule.entries.toList() }
                searchHot = result.value.searchHot
                pushEnabled = result.value.pushEnabled
            }

            is AppResult.Failure -> {
                variant = Skins.home(SkinId.DEFAULT)
                columns = StartupConfig.DEFAULT_HOME_COLUMNS
                searchHot = emptyList()
                pushEnabled = false
            }
        }
        snapshot?.saveLayout(variant, columns)
    }

    /** 首页内容位：轮播/专区/快捷入口/三个卡片位/专题/直播/继续观看，任一失败只降级该模块。 */
    private suspend fun loadContent() {
        categoryLoader.rememberBanners(0, (repository.banners(0) as? AppResult.Success)?.value.orEmpty())
        blocks = (repository.blocks() as? AppResult.Success)?.value.orEmpty()
        links = (repository.links() as? AppResult.Success)?.value.orEmpty()
        // 失败/未配置都落成空配置：UI 据此回退到列表切片，不让整块卡片位消失
        castFeatured.setGlobal((repository.featured() as? AppResult.Success)?.value ?: HomeSpotlight())
        coverWarmup.add(castFeatured.current.items)
        hot = (repository.hot() as? AppResult.Success)?.value ?: HomeSpotlight()
        guess = (repository.guess() as? AppResult.Success)?.value ?: HomeSpotlight()
        pushCount = repository.homePushCount(pushEnabled)
        // 首页这一套也进缓存：从分类切回 0 时不重复请求
        spotlights[0] = hot to guess
        topics = topicRepository.homeTopics(modules)
        lives = liveRepository.homeLives(modules)
        continueWatching = continueWatchingRepository.homeContinueWatching(modules)
    }

    /**
     * 列表失败的状态收敛。
     *
     * 下拉刷新失败时内容仍是上一帧（[HomeUiState.Content]），不能把整页换成错误页，
     * 否则用户既丢了已经铺好的首页、也不知道这次没刷成功；这里补一条一次性提示。
     * 分类切换失败不提示：界面上已经有切换态，再弹一句只会显得页面在报错。
     */
    private fun applyListFailure(typeId: Int, message: String) {
        if (typeId != selectedTypeId) return
        // isRefreshing 必须在 update 之前取：update 会把 Content 的刷新态清掉
        val refreshing = (_state.value as? HomeUiState.Content)?.isRefreshing == true
        _state.update { it.withItemsFailure(message) }
        if (refreshing) _messages.trySend(REFRESH_FAILED_MESSAGE)
        if (_state.value is HomeUiState.Loading) return
        onReady()
    }


    /**
     * 切分类的统一加载：列表与两个卡片位并发去取，全部到齐才提交一次。
     *
     * 分两路各写一次状态的话，先回来的那路会把界面推到半成品——
     * 先是空、再是上一个分类的榜、最后才轮到本分类。
     */
    private suspend fun loadCategory(typeId: Int) {
        val snapshot = categoryLoader.snapshot(typeId)
        if (typeId != selectedTypeId) return
        hot = snapshot.hot; guess = snapshot.guess
        // 专区/快捷入口按分类取；请求失败时保留当前帧，不能把已经铺出来的模块清空
        snapshot.blocks?.let { blocks = it }
        snapshot.links?.let { links = it }
        castFeatured.apply(typeId, snapshot.hero)
        when (val list = snapshot.list) {
            is AppResult.Success ->
                _state.value = contentOf(list.value).copy(isSwitching = false, isRefreshing = false)

            is AppResult.Failure -> _state.update { it.withItemsFailure(list.error.toMessage()) }
        }
        if (_state.value !is HomeUiState.Loading) onReady()
    }

    /** 列表到手：只写当前分类的 UI，切走的分类结果留给缓存自己用。 */
    private fun applyList(typeId: Int, list: List<Vod>) {
        // 用户已经切走：结果留给缓存，别改屏幕上那个分类
        if (typeId != selectedTypeId) return
        val previous = _state.value as? HomeUiState.Content
        _state.value = when {
            // 首页首屏/下拉刷新走这里：内容位一起落地，只换 items 的话后台改完要杀两次
            previous != null -> contentOf(list).copy(
                isSwitching = false,
                isRefreshing = false,
                // 卡片位由 loadCategory/loadContent 单独维护，这里不拿成员变量覆盖，
                // 否则两路请求顺序不同会变成"先显示 A 的榜，再跳成 B 的"
                hot = previous.hot,
                guess = previous.guess,
            )

            list.isEmpty() ->
                HomeUiState.Empty("该分类暂无内容", variant, columns, types, selectedTypeId, searchHot)

            else -> contentOf(list)
        }
        // 首页已经画出最终画面：Content / Empty 都算放行条件。
        // 只认 Content 的话，后台把视频清空后首页停在 Empty，启动层永远等不到信号。
        if (_state.value !is HomeUiState.Loading) firstPage.signal(viewModelScope, list)
    }

    /** 请求失败：骨架要退掉，否则用户停在骨架上看不到"失败了"。 */
    /** 用当前配置拼一个 Content：只有列表是变量，其余沿用已加载好的值。 */
    private fun contentOf(items: List<Vod>): HomeUiState.Content = HomeUiState.Content(
        items = items,
        variant = variant,
        columns = columns,
        types = types,
        selectedTypeId = selectedTypeId,
        banners = categoryLoader.cachedBanners(selectedTypeId),
        blocks = blocks,
        links = links,
        modules = modules,
        continueWatching = continueWatching,
        featured = castFeatured.current,
        hot = hot,
        guess = guess,
        topics = topics,
        lives = lives,
        pushCount = pushCount,
        pushEnabled = pushEnabled,
        searchHot = searchHot,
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

/** 后台模块顺序；缓存缺失或后台没配时退回全部模块。 */
private fun StartupConfig?.moduleOrder(): List<HomeModule> =
    this?.homeModules?.ifEmpty { HomeModule.entries.toList() } ?: HomeModule.entries.toList()

/**
 * 错误文案收敛在一处，避免每个页面各写一套。
 */
internal fun AppError.toMessage(): String = when (this) {
    is AppError.Network -> "网络连接失败，请检查网络后重试"
    is AppError.Http -> "服务异常（$code）"
    is AppError.Business -> message.ifBlank { "请求被拒绝" }
    is AppError.Serialization -> "数据解析失败"
    is AppError.Unknown -> "未知错误"
}

/**
 * 首帧状态：有快照就直接铺成 Content，没有才走 Loading 骨架。
 *
 * 放在类外是为了让 [HomeViewModel] 不超过 detekt 的类体积阈值；
 * 它不碰任何实例状态，只依赖快照与启动配置两份输入。
 */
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

    /** 首页列表请求失败时的状态收敛。 */
private fun HomeUiState.withItemsFailure(message: String): HomeUiState =
    if (this is HomeUiState.Content) copy(isRefreshing = false, isSwitching = false) else HomeUiState.Error(message)

/** 启动配置里影响首页布局的几项：收成一个对象，免得写回函数参数超限。 */
private data class HomeLayout(
    val variant: HomeVariant,
    val columns: Int,
    val modules: List<HomeModule>,
    val searchHot: List<String>,
    val pushEnabled: Boolean,
)

    /** 把启动配置写回当前状态。 */
private fun HomeUiState.withLayout(layout: HomeLayout): HomeUiState = when (this) {
    is HomeUiState.Loading -> HomeUiState.Loading(searchHot = layout.searchHot, modules = layout.modules)
    is HomeUiState.Content -> copy(
        variant = layout.variant,
        columns = layout.columns,
        modules = layout.modules,
        searchHot = layout.searchHot,
        pushEnabled = layout.pushEnabled,
    )

    else -> this
}

/** 下拉刷新失败：内容保持上一帧，只提示这一次。 */
private const val REFRESH_FAILED_MESSAGE = "刷新失败，已显示上次内容"


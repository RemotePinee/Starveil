package com.starveil.feature.detail

import androidx.lifecycle.ViewModel
import androidx.lifecycle.ViewModelProvider
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import com.starveil.core.common.AppError
import com.starveil.core.common.AppResult
import com.starveil.core.data.AuthRepository
import com.starveil.core.data.CommentRepository
import com.starveil.core.data.FavoriteRepository
import com.starveil.core.data.VodRepository
import com.starveil.core.model.defaultSourceIndex
import com.starveil.core.model.Vod
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.receiveAsFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/**
 * 详情页状态持有者。
 *
 * 与的三处差异：
 * 1. 旧页用 `limit=100` 拉一次收藏列表判断是否已收藏，失败分支是空的
 * 判定失败降级成"未收藏"，
 * 点收藏时会重新查询再决定加还是减，不会因为一次抖动把已收藏显示成未收藏。
 * 2. 旧页未登录点收藏直接跳 `LoginActivity`；
 * 只抛一次性事件，跳转交给 :app 的导航，feature 不持有 NavController。
 * 3. 旧页收藏/取消成功后靠重设图标表达状态；
 * 状态在 VM 内更新，UI 只读。
 */
/** 仓库依赖包：构造函数参数压到 2 个，避免 detekt LongParameterList。 */
data class DetailDeps(
    val vodRepository: VodRepository,
    val favoriteRepository: FavoriteRepository,
    val authRepository: AuthRepository,
    val commentRepository: CommentRepository,
    /**
     * 快照读盘用的调度器。生产用 [Dispatchers.IO]；测试传测试调度器，
     * 否则协程会在测试结束后才回到 Main，触发 "Main was reset" 的假失败。
     */
    val ioDispatcher: CoroutineDispatcher = Dispatchers.IO,
)

class DetailViewModel(
    private val deps: DetailDeps,
    private val vodId: Int,
) : ViewModel() {

    /*
     * 首帧先 Loading，快照在 IO 线程读。
     *
     * 以前在构造函数里同步 `cachedDetail()`：详情快照是"一片一个文件"，
     * 上千集的片子光 JSON 解析就要几十毫秒，而 ViewModel 是在**转场动画开始那一帧**
     * 被创建的——主线程被读盘+反序列化占住，用户看到的就是"进详情页卡一下"。
     * 挪到 IO 之后最多多一两帧骨架，动画本身不再掉帧。
     */
    private val _state = MutableStateFlow<DetailUiState>(DetailUiState.Loading)
    val state: StateFlow<DetailUiState> = _state.asStateFlow()

    private val _events = Channel<DetailEvent>(Channel.BUFFERED)
    val events: Flow<DetailEvent> = _events.receiveAsFlow()

    /**
     * 本次进页面是否已经为付费墙降级自动重拉过。
     *
     * 只自动重试一次：判定本身挂了的时候，无限重试只会把接口打满，第二次仍降级就把
     * 出口交给页面的手动重试按钮。判定恢复正常时由 [gateStateOf] 把它清掉。
     */
    private var gateAutoRetryUsed = false

    private val commentController = DetailCommentController(
        context = CommentContext(
            repository = deps.commentRepository,
            authRepository = deps.authRepository,
            vodId = vodId,
        ),
        scope = viewModelScope,
        callbacks = CommentCallbacks(
            notify = ::notify,
            // 详情页没有登录弹层：未登录发布与从前一样只提示一句。
            onSignInRequired = { notify(SIGN_IN_REQUIRED) },
            onPosted = { _events.trySend(DetailEvent.CommentPosted) },
        ),
    )

    /** 评论区状态。与 [state] 分开，评论拉取失败不影响详情主体。 */
    val comments: StateFlow<CommentSectionState> = commentController.state

    init {
        seedFromSnapshot()
        load(keepContent = false)
    }

    /**
     * 用上次的快照铺首帧（后台读，读到了且页面还在 Loading 才生效）。
     *
     * 条件判断必须带 `is Loading`：网络可能先回来（本地/缓存命中时很快），
     * 这时再拿旧快照盖一遍就是"内容闪回旧数据"。
     */
    private fun seedFromSnapshot() {
        viewModelScope.launch {
            val cached = withContext(deps.ioDispatcher) { deps.vodRepository.cachedDetail(vodId) }
                ?: return@launch
            // 快照里的 `gate_degraded` 一律忽略（[DetailUiState.Content.gate] 默认 Ok）：
            // 那是上一次响应的临时状态，冷启动时拿它报警只会让用户对着早已恢复的故障重试
            _state.compareAndSet(DetailUiState.Loading, DetailUiState.Content(vod = cached))
        }
    }

    /** 错误态里的"重试"：整页回到 Loading 再拉一次。 */
    fun retry() = load(keepContent = false)

    /** 重新进页面 / 手动刷新：有内容就保留，避免整页闪白。 */
    fun refresh() = load(keepContent = true)

    /**
     * 付费墙提示条上的「重试」。
     *
     * 先占住自动重试额度再走 [load]：否则这次重拉若仍然降级会立刻再触发一次自动重拉，
     * 用户点一下要打两次接口。`keepContent = true` 保证重拉期间页面不闪白。
     */
    fun retryPlayGate() {
        gateAutoRetryUsed = true
        updateContent { it.copy(gate = DetailGateState.Retrying) }
        load(keepContent = true)
    }

    /** 评论区「重试」或重新进页面：拉第一页。 */
    fun loadComments() = commentController.loadFirstPage()

    /** 展开后底部的「加载更多」：追加下一页。 */
    fun loadMoreComments() = commentController.loadMore()

    /** 「查看全部 N 条」/「收起」：同页展开，不跳路由。 */
    fun toggleCommentsExpanded() = commentController.toggleExpanded()

    /** 发布评论：未登录只提示、不发请求；成功后刷新第一页。 */
    fun submitComment(content: String) = commentController.submit(content)

    /** 切播放源：旧页切 tab 后选集整条换成新源的列表。 */
    fun selectSource(index: Int) = updateContent { it.withSource(index) }

    /** 选集超过 [EPISODE_COLLAPSE_LIMIT] 集时的「展开全部 / 收起」。 */
    fun toggleEpisodeGrid() = updateContent { it.copy(isEpisodeGridExpanded = !it.isEpisodeGridExpanded) }

    /** 选集：只改高亮下标，真正起播由页面回调 `onPlay` 决定。 */
    fun selectEpisode(index: Int) = updateContent { it.withEpisode(index) }

    fun toggleBlurb() = updateContent { it.copy(isBlurbExpanded = !it.isBlurbExpanded) }

    /**
     * 收藏 / 取消收藏。
     *
     * 口径照搬旧页：先查第 1 页收藏列表里有没有本片，再决定调 add 还是 remove
     * （旧 + `:669-690`）。后端没有"切换"语义，
     * 所以不能凭本地状态直接反着调。
     */
    fun toggleFavorite() {
        val content = _state.value as? DetailUiState.Content
        if (content == null || content.favorite.isPending) return
        val previous = content.favorite
        updateContent { it.copy(favorite = DetailFavoriteState.Pending) }
        viewModelScope.launch { requestToggle(previous) }
    }

    private fun load(keepContent: Boolean) {
        val previous = _state.value as? DetailUiState.Content
        if (keepContent && previous != null) {
            updateContent { it.copy(isRefreshing = true) }
        } else if (_state.value !is DetailUiState.Content) {
            // 快照已经铺出内容时不要再打回 Loading，否则刚显示出来的详情又变成转圈
            _state.value = DetailUiState.Loading
        }
        viewModelScope.launch { loadDetail(previous) }
    }

    private suspend fun loadDetail(previous: DetailUiState.Content?) {
        when (val result = deps.vodRepository.detail(vodId)) {
            is AppResult.Success -> applyDetail(result.value, previous)
            is AppResult.Failure -> applyDetailFailure(result.error, previous)
        }
    }

    private suspend fun applyDetail(vod: Vod, previous: DetailUiState.Content?) {
        if (vod.playSources.none { it.episodes.isNotEmpty() }) {
            _state.value = DetailUiState.Empty(EMPTY_SOURCES)
            return
        }
        val sourceIndex = resolveSourceIndex(vod, previous?.sourceIndex ?: 0)
        val episodes = vod.playSources[sourceIndex].episodes
        // 推荐是另一次请求，不在这条成功分支里；旧列表先留着，新数据回来原地替换
        val recommendations = previous?.recommendations.orEmpty()
        _state.value = DetailUiState.Content(
            vod = vod,
            sourceIndex = sourceIndex,
            episodeIndex = previous?.episodeIndex?.takeIf { it in episodes.indices } ?: 0,
            // 收藏状态是一次额外的列表请求，不该挡在首屏渲染前面；先按未收藏画，回来再改
            favorite = previous?.favorite ?: DetailFavoriteState.NotFavorited,
            isBlurbExpanded = previous?.isBlurbExpanded ?: false,
            // 推荐区块不能因为"详情刷新成功"就被清空：之前这里不给 recommendations，
            // 重建后整块推荐消失、只剩骨架，用户屏幕上的内容比刷新前还少。
            recommendations = recommendations,
            // 有旧推荐就按"已有内容"画，没内容才显示骨架
            recommendationsLoading = vod.typeId > 0 && recommendations.isEmpty(),
            // 「展开全部集数」是用户当场的选择，刷新详情不该把长剧重新收回 30 集
            isEpisodeGridExpanded = previous?.isEpisodeGridExpanded ?: false,
            // 试看闸门只在起播时判定一次，详情刷新不会重新请求它；丢掉等于丢提示条
            trySee = previous?.trySee,
            // 判定降级时先成"正在重试"，重拉结果回来再改；降级本身不换页面状态
            gate = gateStateOf(vod),
        )
        commentController.loadFirstPage()
        // 收藏与推荐都是次要内容：并行补，谁先回来谁先上屏
        viewModelScope.launch {
            val favorite = loadFavoriteState()
            updateContent { it.copy(favorite = favorite) }
        }
        viewModelScope.launch { loadRecommendations(vod.typeId) }
        // 付费墙判定降级：整片被当成"未解锁"，复用同一条详情加载链自动重拉一次
        if (vod.gateDegraded) requestGateRetry()
    }

    /**
     * 把 `gate_degraded` 折成提示条状态。
     *
     * 判定恢复正常时顺手清掉「已自动重拉过」的标记：同一次停留里下次再降级仍值得自动
     * 重拉一次，否则只有第一次能自动恢复。
     */
    private fun gateStateOf(vod: Vod): DetailGateState {
        if (!vod.gateDegraded) {
            gateAutoRetryUsed = false
            return DetailGateState.Ok
        }
        return if (gateAutoRetryUsed) DetailGateState.Failed else DetailGateState.Retrying
    }

    /**
     * 判定降级时自动重拉一次详情，走的是 [load] 这条既有入口（不新造请求链）。
     *
     * 只重试一次是有意的：判定是一次数据库查询，抖动多半已经过去；判定真的挂了时
     * 无限重试只会把接口打满，第二次仍降级就把出口交给页面的手动重试按钮。
     */
    private fun requestGateRetry() {
        if (gateAutoRetryUsed) return
        gateAutoRetryUsed = true
        load(keepContent = true)
    }

    /**
     * 相关推荐。旧页在详情成功后按同类型再拉一次列表
     * 失败分支是空 `onError`（`:874-876`）——
     * 推荐只是附加内容，拉不到就保持现状，绝不把详情换成错误态。
     * `typeId` 为 0 表示后端没给类型，直接不请求：旧页这时会带 type=0 拉回全站列表。
     */
    private suspend fun loadRecommendations(typeId: Int) {
        if (typeId <= 0) {
            updateContent { it.copy(recommendationsLoading = false) }
            return
        }
        when (val result = deps.vodRepository.recommend(typeId)) {
            is AppResult.Success -> updateContent {
                it.copy(recommendations = result.value, recommendationsLoading = false)
            }

            // 失败不动 recommendations：一次网络抖动不该用空列表盖掉上一次的好数据，
            // 拉不到就先把骨架收掉、旧推荐继续显示
            is AppResult.Failure -> updateContent { it.copy(recommendationsLoading = false) }
        }
    }

    /**
     * 详情加载失败：首屏给整页错误态；已有内容时只弹提示，
     * 不把用户正在看的页面清空。
     */
    private fun applyDetailFailure(error: AppError, previous: DetailUiState.Content?) {
        val message = error.toDetailMessage()
        if (previous == null) {
            _state.value = DetailUiState.Error(message)
            return
        }
        // 自动重拉失败时状态会一直停在 Retrying，用户没有第二次机会：
        // 降成 Failed 让提示条把手动重试按钮亮出来
        val gate = if (previous.gate == DetailGateState.Retrying) {
            DetailGateState.Failed
        } else {
            previous.gate
        }
        updateContent { it.copy(isRefreshing = false, gate = gate) }
        notify(message)
    }

    /**
     * 进页面时的收藏判定。未登录直接判 `SignedOut`，不发请求——
     * 旧页虽然也先 `isLogin()` 一下，但失败分支是空 catch，
     * 游客会看到"追剧"按钮却点不动。
     */
    private suspend fun loadFavoriteState(): DetailFavoriteState {
        if (deps.authRepository.restore() == null) return DetailFavoriteState.SignedOut
        return when (val listed = deps.favoriteRepository.list(FIRST_PAGE, FAVORITE_PROBE_LIMIT)) {
            is AppResult.Success -> favoriteStateOf(listed.value.any { it.vodId == vodId })
            // 收藏列表失败不阻断详情：按未收藏展示，点收藏时会重新查询再决定加减。
            is AppResult.Failure -> DetailFavoriteState.NotFavorited
        }
    }

    private suspend fun requestToggle(previous: DetailFavoriteState) {
        if (deps.authRepository.restore() == null) {
            updateFavorite(DetailFavoriteState.SignedOut)
            // 收藏未登录：弹登录组件（与竖屏短剧同一口径），不只是一句提示
            _events.trySend(DetailEvent.FavoriteNeedLogin)
            return
        }
        when (val listed = deps.favoriteRepository.list(FIRST_PAGE, FAVORITE_PROBE_LIMIT)) {
            is AppResult.Success -> requestToggle(listed.value.any { it.vodId == vodId })
            is AppResult.Failure -> {
                updateFavorite(previous)
                notify(listed.error.toDetailMessage())
            }
        }
    }

    private suspend fun requestToggle(favorited: Boolean) {
        val target = if (favorited) {
            deps.favoriteRepository.remove(listOf(vodId))
        } else {
            deps.favoriteRepository.add(vodId)
        }
        when (target) {
            is AppResult.Success -> applyFavorite(
                next = favoriteStateOf(!favorited),
                message = if (favorited) UNFAVORITED else FAVORITED,
            )

            is AppResult.Failure -> applyFavorite(
                next = favoriteStateOf(favorited),
                message = target.error.toDetailMessage(),
            )
        }
    }

    private fun applyFavorite(next: DetailFavoriteState, message: String) {
        updateFavorite(next)
        notify(message)
    }

    private fun updateFavorite(favorite: DetailFavoriteState) =
        updateContent { it.copy(favorite = favorite) }

    private fun updateContent(transform: (DetailUiState.Content) -> DetailUiState.Content) {
        _state.update { current ->
            if (current is DetailUiState.Content) transform(current) else current
        }
    }

    private fun notify(message: String) {
        _events.trySend(DetailEvent.Toast(message))
    }

    companion object {
        fun factory(deps: DetailDeps, vodId: Int): ViewModelProvider.Factory = viewModelFactory {
            initializer { DetailViewModel(deps = deps, vodId = vodId) }
        }
    }
}

/**
 * 优先沿用当前选中的源（观看记录 / 深链带进来的那条）；它退役（剧集为空）时
 * 退到第一条有可播地址的线路，地址全被付费墙清空时再退到第一条有剧集的线路。
 * 判据只住 `Vod.defaultSourceIndex`，详情页与播放页不各写一套。
 */
private fun resolveSourceIndex(vod: Vod, preferred: Int): Int =
    vod.defaultSourceIndex(preferred).coerceAtLeast(0)

private fun favoriteStateOf(favorited: Boolean): DetailFavoriteState =
    if (favorited) DetailFavoriteState.Favorited else DetailFavoriteState.NotFavorited

private fun DetailUiState.Content.withSource(index: Int): DetailUiState.Content {
    val lastIndex = vod.playSources.lastIndex
    // 退役线路（剧集为空）不切换：点进去只会是一屏空选集
    val target = vod.playSources.getOrNull(index)?.takeIf { it.episodes.isNotEmpty() }
    // 没有源 / 下标越界 / 退役线路都原样返回；合成一个出口，detekt 的 ReturnCount 上限是 2
    if (lastIndex < 0 || target == null) return this
    // 换源保留同一个集号：不同源的集数可能对不齐，找不到就退回第 1 集。
    // 不能一律重置成第 1 集——那样切源等于把用户踢回开头，还得再点一次集数。
    val nextEpisodeIndex = target.episodes.indexOfFirst {
        it.episodeNumber == selectedEpisode?.episodeNumber
    }
    return copy(
        sourceIndex = index.coerceIn(0, lastIndex),
        episodeIndex = nextEpisodeIndex.coerceAtLeast(0),
        // 换源后集数可能完全不同，回到收起态，避免上一部的"展开全部"漏到新源上。
        isEpisodeGridExpanded = false,
    )
}

private fun DetailUiState.Content.withEpisode(index: Int): DetailUiState.Content {
    val lastIndex = source?.episodes?.lastIndex ?: -1
    return if (lastIndex < 0) this else copy(episodeIndex = index.coerceIn(0, lastIndex))
}

/** 收藏列表固定第 1 页（旧  传 page=1、limit=100）。 */
private const val FIRST_PAGE = 1

/** 判断"是否已收藏"时一次取 100 条，与旧详情页一致；只查 10 条会误判。 */
private const val FAVORITE_PROBE_LIMIT = 100
private const val SIGN_IN_REQUIRED = "请先登录"
private const val FAVORITED = "已收藏"
private const val UNFAVORITED = "已取消收藏"
private const val EMPTY_SOURCES = "该影片暂时没有可播放的剧集"

/**
 * 错误 → 用户可读文案。
 *
 * 与收藏页 `toPageMessage()` 同口径，但那是 feature:user 的内部函数，跨模块不可见，
 * 单独一份；Business 必须透传后端 msg，否则用户不知道是"影片下架"还是"没权限"。
 */
internal fun AppError.toDetailMessage(): String = when (this) {
    is AppError.Business -> message.ifBlank { "请求被拒绝，请稍后重试" }
    is AppError.Network -> "网络异常，请检查网络后重试"
    is AppError.Http -> "服务异常（$code）"
    is AppError.Serialization -> "数据解析失败，请稍后重试"
    is AppError.Unknown -> "未知错误，请稍后重试"
}

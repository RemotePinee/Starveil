package com.starveil.feature.rank

import androidx.lifecycle.ViewModel
import androidx.lifecycle.ViewModelProvider
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import com.starveil.core.common.AppError
import com.starveil.core.common.AppResult
import com.starveil.core.data.RankRepository
import com.starveil.core.model.Vod
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/**
 * 榜单页状态持有者。只调仓库，不发 HTTP（AGENTS.md 第 4 节）。
 *
 * 只有一个维度：日/周/月/总（[RankOrder]）。切换维度就用新排序串从第一页重取，
 * 不重建 ViewModel；仓库只认 [RankOrder.value] 这几种约定的排序串。
 *
 * [pageSize] 默认 20，与旧页面一致，单测可注入更小的值。
 */
class RankViewModel(
    private val repository: RankRepository,
    order: RankOrder = RankOrder.DAY,
    private val pageSize: Int = DEFAULT_PAGE_SIZE,
) : ViewModel() {

    private val _state = MutableStateFlow(initialState(order))
    val state: StateFlow<RankUiState> = _state.asStateFlow()

    /**
     * 首帧状态：有榜单快照就直接铺一屏，冷启动不再整屏转圈。
     * 没有快照就交给 [loadBoard] 正常拉网络。
     */
    private fun initialState(order: RankOrder): RankUiState {
        val cached = repository.cachedRankBoard().orEmpty()
        return if (cached.isEmpty()) {
            RankUiState(order = order)
        } else {
            RankUiState(
                order = order,
                board = RankBoardState.Content(
                    items = cached,
                    page = FIRST_PAGE,
                    endReached = cached.size < pageSize,
                ),
            )
        }
    }

    private var boardJob: Job? = null

    init {
        loadBoard(FIRST_PAGE)
    }

    /**
     * 切换日/周/月/总：维度先落状态再发请求，保证顶栏高亮与列表数据是同一次查询的结果。
     */
    fun selectOrder(order: RankOrder) {
        if (order == _state.value.order) return
        _state.update { it.copy(order = order, board = it.board.refreshing()) }
        loadBoard(FIRST_PAGE)
    }

    /** 触底加载下一页。已经在加载或已到底时直接忽略。 */
    fun loadMore() {
        val board = _state.value.board as? RankBoardState.Content ?: return
        if (!board.isAppending && !board.endReached) {
            loadBoard(board.page + 1)
        }
    }

    /** 失败重试：首页失败重拉首页，翻页失败重试下一页。 */
    fun retry() {
        val board = _state.value.board
        if (board is RankBoardState.Content && board.appendError != null) {
            loadBoard(board.page + 1)
        } else if (board !is RankBoardState.Content) {
            loadBoard(FIRST_PAGE)
        }
    }

    private fun loadBoard(page: Int) {
        boardJob?.cancel()
        markBoardLoading(page)
        val order = _state.value.order.value
        boardJob = viewModelScope.launch {
            when (val result = repository.board(order, TYPE_ALL, page, pageSize)) {
                is AppResult.Success -> applyBoardPage(page, result.value)
                is AppResult.Failure -> applyBoardFailure(page, result.error)
            }
        }
    }

    private fun markBoardLoading(page: Int) {
        _state.update { state ->
            val board = state.board
            if (page == FIRST_PAGE) {
                // 已有列表（含快照铺的首帧）只打刷新标记，别把内容清成整屏转圈。
                state.copy(board = state.board.refreshing())
            } else if (board is RankBoardState.Content) {
                state.copy(board = board.copy(isAppending = true, appendError = null))
            } else {
                state
            }
        }
    }

    /** 首页替换、翻页追加，统一按 id 去重（后端重复时不会出重复卡片）。 */
    private fun applyBoardPage(page: Int, vods: List<Vod>) {
        _state.update { state ->
            val existing = (state.board as? RankBoardState.Content)?.items.orEmpty()
            val merged = if (page == FIRST_PAGE) vods else existing + vods
            val items = merged.distinctBy { it.id }
            val board = if (items.isEmpty()) {
                RankBoardState.Empty
            } else {
                RankBoardState.Content(
                    items = items,
                    page = page,
                    endReached = vods.size < pageSize,
                )
            }
            state.copy(board = board)
        }
    }

    /** 首页失败才整体报错；翻页失败保留已有列表，只在底部挂重试文案。 */
    private fun applyBoardFailure(page: Int, error: AppError) {
        val message = error.toMessage()
        _state.update { state ->
            val board = state.board
            val next = if (page == FIRST_PAGE || board !is RankBoardState.Content) {
                RankBoardState.Error(message)
            } else {
                board.copy(isAppending = false, appendError = message)
            }
            state.copy(board = next)
        }
    }

    companion object {
        private const val FIRST_PAGE = 1
        private const val DEFAULT_PAGE_SIZE = 20

        /** `type=0`：全站榜（不再按分类过滤）。 */
        private const val TYPE_ALL = 0

        fun factory(
            repository: RankRepository,
            order: RankOrder = RankOrder.DAY,
        ): ViewModelProvider.Factory = viewModelFactory {
            initializer { RankViewModel(repository = repository, order = order) }
        }
    }
}

/** 错误文案收敛在页面自己的文件里，避免跨模块共享字符串（与 HomeViewModel 同口径）。 */
private fun AppError.toMessage(): String = when (this) {
    is AppError.Network -> "网络连接失败，请检查网络后重试"
    is AppError.Http -> "服务异常（$code）"
    is AppError.Business -> message.ifBlank { "请求被拒绝" }
    is AppError.Serialization -> "数据解析失败"
    is AppError.Unknown -> "未知错误"
}

package com.starveil.feature.rank

import com.starveil.core.model.Vod

/**
 * 榜单页状态。不可变，通过 StateFlow 暴露（AGENTS.md 第 5 节）。
 *
 * 只有一个维度：[order]（日/周/月/总）。**没有分类**——排行榜回答的是
 * "这段时间全站在看什么"，分类导航在首页与筛选页已经有了；
 * 榜单再挂一层分类下拉，既和站点分类树对不齐，也会出现"同名分类""只有四个分类"
 * 这类和数据无关的困惑。
 *
 * [order] 同时是请求参数：顶部分段选中的值就是实际发出去的 `order_by`，
 * 不另存一份"待生效维度"。
 */
data class RankUiState(
    val order: RankOrder = RankOrder.DAY,
    val board: RankBoardState = RankBoardState.Idle,
)

/**
 * 榜单列表状态。
 *
 * [Content.appendError] 与 [Content.items] 并存：翻页失败不清空已有列表，只在底部给重试入口。
 */
sealed interface RankBoardState {

    /** 首次请求还没发出。 */
    data object Idle : RankBoardState

    /** 首页加载中，或换维度后等待新数据。 */
    data object Loading : RankBoardState

    /** 接口成功但该维度内没有任何播放记录。 */
    data object Empty : RankBoardState

    /** 首页请求失败，没有可展示的列表。 */
    data class Error(val message: String) : RankBoardState

    data class Content(
        val items: List<Vod>,
        val page: Int,
        val isAppending: Boolean = false,
        val endReached: Boolean = false,
        val appendError: String? = null,
        /** 换维度后正在拉新的一页：保留旧榜单一屏，不退回整屏转圈。 */
        val isRefreshing: Boolean = false,
    ) : RankBoardState
}

/**
 * 保留已有列表、只打上"正在换数据"的标记；还没有列表时仍回到 Loading。
 */
internal fun RankBoardState.refreshing(): RankBoardState =
    if (this is RankBoardState.Content) {
        copy(page = 1, endReached = false, isRefreshing = true)
    } else {
        RankBoardState.Loading
    }

/**
 * 排序串。取值与后端 `order_by` 一一对应，后端按它决定统计时间窗。
 *
 * 语义：**该时间窗内的播放次数**（`vod_play_daily` 求和），不是累计点击量。
 */
enum class RankOrder(val value: String, val label: String) {
    ALL("vod_hits desc", "总榜"),
    MONTH("vod_hits_month desc", "月榜"),
    WEEK("vod_hits_week desc", "周榜"),
    DAY("vod_hits_day desc", "日榜"),
}

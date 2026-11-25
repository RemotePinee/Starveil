package com.starveil.feature.home

import androidx.compose.foundation.lazy.LazyListScope
import com.starveil.core.model.Vod

/**
 * 首页三个「卡片位」模块：热度榜与猜你喜欢。
 *
 * 三者（编辑精选在 HomeScreen 里内联）在后台是同一套结构 `{title,subtitle,vods}`，
 * 副标题都走 [SectionTitle] 的第二行。迁出 HomeScreen 是为了按职责切开：
 * 那一页负责模块编排，这里负责"一个卡片位具体怎么摆"。
 */

/** 热度榜：优先用后台配置；为空（老后端）时沿用「列表从第四条起」的切片。 */
internal fun LazyListScope.hotSection(
    state: HomeUiState.Content,
    actions: HomeActions,
) {
    val hotItems = state.hot.items.ifEmpty { state.items.drop(HOT_SKIP) }
    item {
        SectionTitle(
            title = state.hot.title.ifBlank { "热度榜" },
            subtitle = state.hot.subtitle,
        )
    }
    if (hotItems.isEmpty()) {
        item { RankRowPlaceholder() }
    } else {
        item { RankRow(items = hotItems, onVodClick = actions.onVodClick) }
    }
}

/** 猜你喜欢：同上，回退切片从第七条起。 */
internal fun LazyListScope.guessSection(
    state: HomeUiState.Content,
    actions: HomeActions,
) {
    // 末行不留空位：回退切片是"主列表去掉前 6 部"，三列时除不尽要补齐。
    val fallback = state.items.drop(GUESS_SKIP).ifEmpty { state.items }
    val guessItems = gridFilled(state.guess.items.ifEmpty { fallback }, state.columns)
    item {
        SectionTitle(
            title = state.guess.title.ifBlank { "猜你喜欢" },
            subtitle = state.guess.subtitle,
        )
    }
    if (guessItems.isEmpty()) {
        item { PosterRowsPlaceholder(columns = state.columns) }
    } else {
        item {
            PosterRows(
                items = guessItems,
                columns = state.columns,
                onVodClick = actions.onVodClick,
            )
        }
    }
}

/** 热度榜回退切片从第几条起：前 3 部通常已经出现在顶部列表里。 */
private const val HOT_SKIP = 3

/** 猜你喜欢回退切片从第几条起：前 6 部通常已经出现在轮播或推荐条里。 */
private const val GUESS_SKIP = 6

/**
 * 截到整行：末行不足一整行时丢掉尾部，网格最后一行才不会空出格子。
 *
 * 不足一整行时原样返回——这时候"少两个"比"什么都不显示"更糟。
 */
private fun gridFilled(items: List<Vod>, columns: Int): List<Vod> {
    val cols = columns.coerceAtLeast(1)
    if (items.size < cols) return items
    return items.take(items.size - items.size % cols)
}

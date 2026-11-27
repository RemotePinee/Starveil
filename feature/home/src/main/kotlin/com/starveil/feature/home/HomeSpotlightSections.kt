package com.starveil.feature.home

import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.items
import androidx.compose.ui.Modifier
import com.starveil.core.designsystem.token.Spacing
import com.starveil.core.model.Vod

/**
 * 首页模块区块渲染：轮播、精选、快捷入口、继续观看、栏目、专题、直播、热度榜、猜你喜欢。
 *
 * 从 `HomeScreen.kt` 拆到这里保持两份文件各在 400 行以内，并把函数参数数收进 detekt 阈值。
 */
internal fun LazyListScope.featuredSection(params: HomeSectionParams) {
    val list = visibleVods(params.state.featured.items, params.broken)
    if (list.isEmpty()) return
    item {
        SectionTitle(
            title = params.state.featured.title.ifBlank { "编辑精选" },
            subtitle = params.state.featured.subtitle,
            action = HOME_MORE_LABEL,
            onAction = { params.actions.onMore(HomeMoreTarget.Featured(params.state.selectedTypeId)) },
        )
    }
    item { EditorialRow(items = list, onVodClick = params.actions.onVodClick) }
}

internal fun LazyListScope.discoverTopicSection(params: HomeSectionParams) {
    val list = visibleTopics(params.state.topics, params.broken)
    if (list.isEmpty()) return
    item {
        SectionTitle(
            title = "专题",
            action = HOME_MORE_LABEL,
            onAction = { params.actions.onMore(HomeMoreTarget.Topic) },
        )
    }
    item { TopicRow(items = list, onClick = params.actions.onTopicClick) }
}

internal fun LazyListScope.discoverLiveSection(params: HomeSectionParams) {
    val list = visibleLives(params.state.lives, params.broken)
    if (list.isEmpty()) return
    item {
        SectionTitle(
            title = "直播",
            action = HOME_MORE_LABEL,
            onAction = { params.actions.onMore(HomeMoreTarget.Live) },
        )
    }
    item { LiveRow(items = list, onClick = params.actions.onLiveClick) }
}

internal fun LazyListScope.bannerSection(params: HomeSectionParams) {
    val list = visibleBanners(params.state.banners, params.broken)
    if (list.isEmpty()) return
    item { BannerHero(list, params.actions.onBannerClick, params.coverProgress) }
    item { Spacer(Modifier.height(Spacing.xs)) }
}

internal fun LazyListScope.linksSection(params: HomeSectionParams) {
    val list = visibleLinks(params.state.links, params.broken)
    if (list.isEmpty()) return
    item { Spacer(Modifier.height(Spacing.md)) }
    item { HomeLinksRow(links = list, onClick = params.actions.onLinkClick) }
}

internal fun LazyListScope.continueSection(params: HomeSectionParams) {
    val list = visibleContinueWatching(params.state.continueWatching, params.broken)
    if (list.isEmpty()) return
    item {
        ContinueWatchingSection(
            items = list,
            onVodClick = params.actions.onVodClick,
            onMore = { params.actions.onMore(HomeMoreTarget.Continue) },
        )
    }
}

internal fun LazyListScope.blocksSection(params: HomeSectionParams) {
    val state = params.state
    items(visibleBlocks(state.blocks, params.broken), key = { it.id }) { block ->
        HomeBlockSection(
            block = block,
            onVodClick = params.actions.onVodClick,
            onMore = {
                params.actions.onMore(resolveBlockMoreTarget(block, state.types, state.selectedTypeId))
            },
        )
    }
}

/** 热度榜：优先用后台配置；为空（老后端）时沿用「列表从第四条起」的切片。 */
internal fun LazyListScope.hotSection(
    state: HomeUiState.Content,
    actions: HomeActions,
    broken: HomeBrokenImages,
) {
    val rawHot = state.hot.items.ifEmpty { state.items.drop(HOT_SKIP) }
    val hotItems = visibleVods(rawHot, broken)
    if (rawHot.isNotEmpty() && hotItems.isEmpty()) {
        return
    }
    item {
        SectionTitle(
            title = state.hot.title.ifBlank { "热度榜" },
            subtitle = state.hot.subtitle,
            action = HOME_MORE_LABEL,
            onAction = { actions.onMore(HomeMoreTarget.Hot(state.selectedTypeId)) },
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
    broken: HomeBrokenImages,
) {
    // 末行不留空位：回退切片是"主列表去掉前 6 部"，三列时除不尽要补齐。
    val fallback = state.items.drop(GUESS_SKIP).ifEmpty { state.items }
    val rawGuess = state.guess.items.ifEmpty { fallback }
    val guessItems = gridFilled(visibleVods(rawGuess, broken), state.columns)
    if (rawGuess.isNotEmpty() && guessItems.isEmpty()) {
        return
    }
    item {
        SectionTitle(
            title = state.guess.title.ifBlank { "猜你喜欢" },
            subtitle = state.guess.subtitle,
            action = HOME_MORE_LABEL,
            onAction = { actions.onMore(HomeMoreTarget.Guess(state.selectedTypeId)) },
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
internal fun gridFilled(items: List<Vod>, columns: Int): List<Vod> {
    val cols = columns.coerceAtLeast(1)
    if (items.size < cols) return items
    return items.take(items.size - items.size % cols)
}

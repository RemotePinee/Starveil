package com.starveil.feature.player

import com.starveil.core.model.defaultSourceIndex
import com.starveil.core.model.ShortPlay
import com.starveil.core.model.Vod

/**
 * 竖屏状态。[sourceIndex] 由 `Vod.defaultSourceIndex()` 选出（退役线路已被跳过），
 * 剧集列表、标题与「共 N 集」都取这条线路。
 */
internal fun verticalStateOf(vod: Vod, sourceIndex: Int): VerticalPlayUiState {
    val episodes = vod.playSources.getOrNull(sourceIndex)?.episodes.orEmpty()
        .mapIndexed { index, playUrl ->
            VerticalEpisode(
                index = index,
                number = playUrl.episodeNumber,
                title = playUrl.title.ifBlank { "第 ${playUrl.episodeNumber} 集" },
                url = playUrl.url,
            )
        }
    return VerticalPlayUiState(
        vodId = vod.id,
        title = vod.name,
        cover = vod.poster,
        description = vod.blurb.orEmpty(),
        category = vod.typeName.orEmpty(),
        categoryParent = vod.typeParentName.orEmpty(),
        typeId = vod.typeId,
        episodes = episodes,
        isLoading = false,
        errorMessage = if (episodes.isEmpty()) MSG_NO_EPISODE else null,
    )
}

/**
 * 首帧的「共 N 集」：快照里的线路可能是合并前的旧列表，按同一套选源规则取。
 */
private fun cachedEpisodeCount(cached: Vod?): Int? =
    cached?.let { it.playSources.getOrNull(it.defaultSourceIndex())?.episodes?.size }

/** 首帧只复用展示字段，地址与权限仍等本次详情请求。 */
internal fun verticalInitialState(
    vodId: Int,
    preview: ShortPlay?,
    cached: Vod?,
): VerticalPlayUiState = VerticalPlayUiState(
    vodId = vodId,
    title = preview?.title?.takeIf(String::isNotBlank) ?: cached?.name.orEmpty(),
    cover = preview?.cover?.takeIf(String::isNotBlank) ?: cached?.poster,
    // 列表简介若为空白（如旧缓存快照），回落到详情缓存，不把已有简介盖成空串
    description = preview?.blurb?.takeIf(String::isNotBlank) ?: cached?.blurb.orEmpty(),
    category = preview?.category?.takeIf(String::isNotBlank) ?: cached?.typeName.orEmpty(),
    // 父分类也走首帧预览：详情没回来之前药丸就得是对的，否则会先显示上一部剧的父分类。
    categoryParent = preview?.categoryParent?.takeIf(String::isNotBlank) ?: cached?.typeParentName.orEmpty(),
    typeId = cached?.typeId ?: 0,
    episodeCountHint = preview?.episodeCount ?: cachedEpisodeCount(cached) ?: 0,
)

internal fun VerticalPlayUiState.metadataOnly(): VerticalPlayUiState = VerticalPlayUiState(
    vodId = vodId,
    title = title, cover = cover, description = description,
    category = category, categoryParent = categoryParent, typeId = typeId,
    episodeCountHint = episodeCount,
)

package com.starveil.feature.home

import androidx.compose.runtime.Stable
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.staticCompositionLocalOf
import com.starveil.core.model.ContinueWatching
import com.starveil.core.model.HomeBanner
import com.starveil.core.model.HomeBlock
import com.starveil.core.model.HomeLink
import com.starveil.core.model.LiveChannel
import com.starveil.core.model.Topic
import com.starveil.core.model.Vod
import com.starveil.core.model.VodType

internal class HomeSectionParams(
    val state: HomeUiState.Content,
    val actions: HomeActions,
    val coverProgress: Float,
    val broken: HomeBrokenImages,
)

/** 首页加载失败或为空的图片 URL 登记表：任一卡片失败后同页与跨 Tab 立即隐藏。 */
@Stable
internal class HomeBrokenImages {
    private val failed = mutableStateMapOf<String, Unit>()

    fun markFailed(url: String?) {
        val clean = url?.trim().orEmpty()
        if (clean.isNotEmpty()) failed[clean] = Unit
    }

    fun isUsable(url: String?): Boolean {
        val clean = url?.trim().orEmpty()
        return clean.isNotEmpty() && !failed.containsKey(clean)
    }

    fun clear() {
        failed.clear()
    }
}

internal val LocalHomeBrokenImages = staticCompositionLocalOf<HomeBrokenImages?> { null }

internal const val HOME_MORE_LABEL = "更多"

internal fun visibleBanners(
    banners: List<HomeBanner>,
    broken: HomeBrokenImages,
): List<HomeBanner> = banners.filter { broken.isUsable(it.pic) }

internal fun visibleVods(
    items: List<Vod>,
    broken: HomeBrokenImages,
): List<Vod> = items.filter { broken.isUsable(it.poster) }

internal fun visibleLinks(
    links: List<HomeLink>,
    broken: HomeBrokenImages,
): List<HomeLink> = links.filter { it.bg.isBlank() || broken.isUsable(it.bg) }

internal fun visibleBlocks(
    blocks: List<HomeBlock>,
    broken: HomeBrokenImages,
): List<HomeBlock> = blocks.mapNotNull { block ->
    val vods = visibleVods(block.vods, broken)
    if (vods.isEmpty()) null else block.copy(vods = vods)
}

internal fun continueCoverUrl(item: ContinueWatching): String? =
    item.vodPicSlide?.takeIf(String::isNotBlank) ?: item.vodPic

internal fun visibleContinueWatching(
    items: List<ContinueWatching>,
    broken: HomeBrokenImages,
): List<ContinueWatching> = items.filter { broken.isUsable(continueCoverUrl(it)) }

internal fun visibleTopics(
    items: List<Topic>,
    broken: HomeBrokenImages,
): List<Topic> = items.filter { broken.isUsable(it.poster) }

internal fun visibleLives(
    items: List<LiveChannel>,
    broken: HomeBrokenImages,
): List<LiveChannel> = items.filter { broken.isUsable(it.cover) }

/** 首页栏目「更多」的目标分类：当前不在特定分类 Tab 时，尝试按栏目标题或统一子分类对齐片库。 */
internal fun resolveBlockMoreTarget(
    block: HomeBlock,
    types: List<VodType>,
    selectedTypeId: Int,
): HomeMoreTarget.Block = HomeMoreTarget.Block(
    typeId = resolveBlockTypeId(block, types, selectedTypeId),
    title = block.title,
)

private fun resolveBlockTypeId(
    block: HomeBlock,
    types: List<VodType>,
    selectedTypeId: Int,
): Int {
    val byTitle = types.firstOrNull { type ->
        val name = type.name.trim()
        name.isNotEmpty() && matchesBlockTitle(block.title, name)
    }
    val vodTypes = block.vods.map { it.typeId }.filter { it > 0 }.distinct()
    return when {
        selectedTypeId > 0 -> selectedTypeId
        byTitle != null -> byTitle.id
        vodTypes.size == 1 -> vodTypes.first()
        else -> 0
    }
}

private fun matchesBlockTitle(blockTitle: String, typeName: String): Boolean =
    blockTitle.contains(typeName) || typeName.contains(blockTitle)

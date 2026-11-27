package com.starveil.feature.home

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.style.TextOverflow
import com.starveil.core.designsystem.component.PosterImage
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.AppShape
import com.starveil.core.designsystem.token.Spacing
import com.starveil.core.model.HomeBlock
import com.starveil.core.model.Vod

/**
 * 专区：横滑时只露一张半提示可滑；网格复用海报网格。
 */
@Composable
fun HomeBlockSection(
    block: HomeBlock,
    onVodClick: (Vod) -> Unit,
    onMore: () -> Unit = {},
) {
    val broken = LocalHomeBrokenImages.current
    val vods = if (broken != null) visibleVods(block.vods, broken) else block.vods
    if (vods.isEmpty()) {
        return
    }
    Column(modifier = Modifier.fillMaxWidth()) {
        // subtitle 是"标题下方的一句说明"，不是右上角的操作文案：
        // 之前塞进 action，会渲染成一块可点的灰字，点了也没反应（onAction 默认空）。
        SectionTitle(
            title = block.title,
            subtitle = block.subtitle,
            action = HOME_MORE_LABEL,
            onAction = onMore,
        )
        when (block.layout) {
            "grid2", "grid3" -> PosterRows(
                items = vods,
                columns = if (block.layout == "grid2") 2 else 3,
                onVodClick = onVodClick,
            )

            else -> BlockStripe(vods = vods, onVodClick = onVodClick)
        }
    }
}

/** 专区横滑条：一屏露两张半；宽度与海报比例跟真实卡片共用一套常量。 */
@Composable
private fun BlockStripe(vods: List<Vod>, onVodClick: (Vod) -> Unit) {
    val broken = LocalHomeBrokenImages.current
    LazyRow(
        contentPadding = PaddingValues(horizontal = Spacing.lg),
        horizontalArrangement = Arrangement.spacedBy(Spacing.sm),
    ) {
        items(items = vods, key = { it.id }) { vod ->
            Column(
                modifier = Modifier
                    .width(BLOCK_CARD_WIDTH)
                    .clickable { onVodClick(vod) },
            ) {
                PosterImage(
                    url = vod.poster,
                    contentDescription = vod.name,
                    modifier = Modifier
                        .fillMaxWidth()
                        .aspectRatio(BLOCK_RATIO),
                    shape = AppShape.small,
                    onError = { broken?.markFailed(vod.poster) },
                )
                Spacer(Modifier.height(Spacing.xs))
                Text(
                    text = vod.name,
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onBackground,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
    }
}

private val BLOCK_CARD_WIDTH = Spacing.xxl * 2 + Spacing.lg

/** 专区卡片比例：跟真实卡片同一套值。 */
private const val BLOCK_RATIO = 0.66f

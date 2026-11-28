package com.starveil.feature.home

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import com.starveil.core.designsystem.interaction.hapticClick
import com.starveil.core.designsystem.component.PosterImage
import com.starveil.core.designsystem.component.SkeletonBlock
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.AppShape
import com.starveil.core.designsystem.token.Spacing
import com.starveil.core.model.Vod

/**
 * 区块标题：左侧主标题（可选副标题压在标题下方），右侧可选的"更多"。
 *
 * 副标题来自后台卡片位的 `subtitle`（编辑精选 / 热度榜 / 猜你喜欢共用这套结构）。
 * 之前组件只接标题，接口下发了也会被丢掉——热度榜"有值却看不到"就是这么来的。
 */
@Composable
fun SectionTitle(
    title: String,
    subtitle: String? = null,
    action: String? = null,
    onAction: () -> Unit = {},
) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = Spacing.lg, vertical = Spacing.sm),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = title,
                style = MaterialTheme.typography.headlineSmall,
                color = MaterialTheme.colorScheme.onBackground,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            // 空串按"没配"处理：后台字段 NOT NULL 默认空串，不能非 null 就占一行
            if (!subtitle.isNullOrBlank()) {
                Text(
                    text = subtitle,
                    style = MaterialTheme.typography.bodySmall,
                    color = starveilExtraColors.textFaint,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.padding(top = Spacing.xxs),
                )
            }
        }
        if (action != null) {
            Text(
                text = action,
                style = MaterialTheme.typography.bodySmall,
                color = starveilExtraColors.textFaint,
                modifier = Modifier
                    .padding(start = Spacing.sm)
                    .hapticClick(onClick = onAction),
            )
        }
    }
}

/**
 * 编辑精选：横向宽卡（16:9），一行露出下一张的一部分，提示可以横滑。
 *
 * 为什么从"两列竖卡"改成横卡：竖卡一屏只放得下两张，缩略信息还不如海报墙；
 * 横卡用的是后台配的横图（backdrop），一屏能扫到两张多一点，正好配一行副标题。
 *
 * 三个取舍（不花哨，但要像被设计过）：
 *  - 片名压在图上，只留底部一条深色渐变，不整图压暗——图本身才是内容；
 *  - 副标题只放"年份 · 备注"，不堆标签，没有就不占位；
 *  - 卡片宽 78% 屏宽，不是整屏：露出下一张边缘，用户一眼知道能滑。
 */
@Composable
fun EditorialRow(
    items: List<Vod>,
    onVodClick: (Vod) -> Unit,
) {
    val list = items.take(EDITORIAL_MAX)
    if (list.isEmpty()) {
        return
    }
    LazyRow(
        contentPadding = PaddingValues(horizontal = Spacing.lg),
        horizontalArrangement = Arrangement.spacedBy(Spacing.sm),
    ) {
        items(items = list, key = { it.id }) { vod ->
            EditorialWideCard(vod = vod, onClick = { onVodClick(vod) })
        }
    }
}

/** 一张横向精选：横图 + 底部片名 + 一行最小副标题。 */
@Composable
private fun EditorialWideCard(vod: Vod, onClick: () -> Unit) {
    val width = LocalConfiguration.current.screenWidthDp.dp * EDITORIAL_WIDTH_FRACTION
    // CompositionLocal 先读出来：onError 是普通 lambda，不能在里面读 CompositionLocal
    val broken = LocalHomeBrokenImages.current
    Box(
        modifier = Modifier
            .width(width)
            .aspectRatio(EDITORIAL_WIDE_RATIO)
            .clip(AppShape.large)
            .background(starveilExtraColors.scrimStrong)
            .hapticClick(onClick = onClick),
    ) {
        PosterImage(
            url = vod.backdrop?.takeIf { it.isNotBlank() } ?: vod.poster,
            contentDescription = vod.name,
            modifier = Modifier.fillMaxSize(),
            shape = AppShape.large,
            onError = { broken?.markFailed(vod.poster) },
        )
        Box(
            modifier = Modifier
                .fillMaxSize()
                .background(
                    Brush.verticalGradient(
                        EDITORIAL_SCRIM_START to starveilExtraColors.heroScrimStart,
                        1f to starveilExtraColors.heroScrimEnd,
                    ),
                ),
        )
        Column(
            modifier = Modifier
                .align(Alignment.BottomStart)
                .padding(horizontal = Spacing.sm, vertical = Spacing.sm),
        ) {
            Text(
                text = vod.name,
                style = MaterialTheme.typography.titleMedium,
                fontWeight = FontWeight.SemiBold,
                color = starveilExtraColors.onImage,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            /*
             * 副标题取简介：编辑精选页里没有"备注"这一栏可填，只有简介是运营真正维护过的内容。
             * 单行 + 省略号——横卡的高度由 16:9 定死，多行会被裁掉半行字。
             */
            val subtitle = vod.blurb?.takeIf { it.isNotBlank() }
                ?: vod.year?.takeIf { it.isNotBlank() }
                .orEmpty()
            if (subtitle.isNotEmpty()) {
                Spacer(Modifier.height(Spacing.xxs))
                Text(
                    text = subtitle,
                    style = MaterialTheme.typography.bodySmall,
                    color = starveilExtraColors.onImage.copy(alpha = EDITORIAL_META_ALPHA),
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
    }
}

/** 热度榜：一行一张横滑，后台配几条就出几条。 */
@Composable
fun RankRow(
    items: List<Vod>,
    onVodClick: (Vod) -> Unit,
) {
    if (items.isEmpty()) {
        return
    }
    // 横向滚动：后台配几条就出几条，不再截到一行三张。
    LazyRow(
        contentPadding = PaddingValues(horizontal = Spacing.lg),
        horizontalArrangement = Arrangement.spacedBy(Spacing.sm),
    ) {
        itemsIndexed(items = items, key = { _, vod -> vod.id }) { index, vod ->
            RankCard(
                vod = vod,
                rank = index + 1,
                onClick = { onVodClick(vod) },
            )
        }
    }
}

/** 榜单的一张：海报 + 片名 + 集数。 */
@Composable
private fun RankCard(vod: Vod, rank: Int, onClick: () -> Unit) {
    Column(
        modifier = Modifier
            .width(RANK_CARD_WIDTH)
            .hapticClick(onClick = onClick),
    ) {
        Box {
            PosterWithTitle(
                vod = vod,
                ratio = POSTER_RATIO,
                titleStyle = MaterialTheme.typography.titleMedium,
                showTitle = false,
            )
            Badge(
                text = "TOP$rank",
                modifier = Modifier
                    .align(Alignment.TopStart)
                    .padding(Spacing.xs),
            )
        }
        Spacer(Modifier.height(Spacing.xs))
        Text(
            text = vod.name,
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onBackground,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
        Text(
            text = vod.remarks.orEmpty(),
            style = MaterialTheme.typography.labelSmall,
            color = starveilExtraColors.textFaint,
            maxLines = 1,
        )
    }
}

/** 普通海报网格：按列数把列表切成行，避免在 LazyColumn 里嵌 LazyVerticalGrid。 */
@Composable
fun PosterRows(
    items: List<Vod>,
    columns: Int,
    onVodClick: (Vod) -> Unit,
) {
    val safeColumns = columns.coerceIn(1, MAX_COLUMNS)
    Column(
        modifier = Modifier.padding(horizontal = Spacing.lg),
        verticalArrangement = Arrangement.spacedBy(Spacing.md),
    ) {
        items.chunked(safeColumns).forEach { row ->
            Row(horizontalArrangement = Arrangement.spacedBy(Spacing.sm)) {
                row.forEach { vod ->
                    PosterCell(vod = vod, onClick = { onVodClick(vod) })
                }
                // 最后一行不足列数时补空位，保持卡片宽度一致
                repeat(safeColumns - row.size) {
                    Spacer(Modifier.weight(1f))
                }
            }
        }
    }
}

/** 海报网格的一格：海报 + 片名，比例与圆角跟真实海报一致。 */
@Composable
private fun RowScope.PosterCell(vod: Vod, onClick: () -> Unit) {
    val broken = LocalHomeBrokenImages.current
    Column(
        modifier = Modifier
            .weight(1f)
            .hapticClick(onClick = onClick),
    ) {
        PosterImage(
            url = vod.poster,
            contentDescription = vod.name,
            modifier = Modifier
                .fillMaxWidth()
                .aspectRatio(POSTER_RATIO),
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

@Composable
private fun PosterWithTitle(
    vod: Vod,
    ratio: Float,
    titleStyle: TextStyle,
    showTitle: Boolean = true,
) {
    val broken = LocalHomeBrokenImages.current
    Box(
        modifier = Modifier
            .fillMaxWidth()
            .aspectRatio(ratio)
            .clip(AppShape.medium),
    ) {
        PosterImage(
            url = vod.poster,
            contentDescription = vod.name,
            modifier = Modifier.fillMaxSize(),
            shape = AppShape.medium,
            onError = { broken?.markFailed(vod.poster) },
        )
        if (showTitle) {
            // 压暗层只为托住底部片名：没有片名的卡片（榜单）不该有一道黑色渐变
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .background(
                        Brush.verticalGradient(
                            0.6f to starveilExtraColors.heroScrimStart,
                            1f to starveilExtraColors.heroScrimEnd,
                        ),
                    ),
            )
            Text(
                text = vod.name,
                style = titleStyle,
                color = MaterialTheme.colorScheme.onSurface,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier
                    .align(Alignment.BottomStart)
                    .padding(Spacing.md),
            )
        }
    }
}

/** 小角标（TOP / 独播 / 会员）。 */
@Composable
fun Badge(text: String, modifier: Modifier = Modifier) {
    Surface(
        modifier = modifier,
        shape = AppShape.small,
        color = starveilExtraColors.badge,
    ) {
        Text(
            text = text,
            style = MaterialTheme.typography.labelSmall,
            fontWeight = FontWeight.Bold,
            color = MaterialTheme.colorScheme.onPrimary,
            modifier = Modifier.padding(horizontal = Spacing.xs, vertical = Spacing.xxs),
        )
    }
}

/** 编辑精选横卡：16:9、宽 78% 屏宽（露出下一张边缘）、压暗起点与副标题透明度。 */
private const val EDITORIAL_WIDE_RATIO = 16f / 9f
/** 编辑精选横卡：16:9、宽 68% 屏宽（露出下一张边缘，又不至于一张占满屏）。 */
private const val EDITORIAL_WIDTH_FRACTION = 0.68f
private const val EDITORIAL_SCRIM_START = 0.45f
private const val EDITORIAL_META_ALPHA = 0.72f

/** 横滑里最多摆几张：再多也滑不到，后台配多了只取前面这些。 */
private const val EDITORIAL_MAX = 8

/** 竖版海报宽高比；骨架也照它摆，切分类时布局不会跳一下。 */
internal const val POSTER_RATIO = 0.66f

/** 行内最多摆几张：列数固定，后台数据只切分不改变排布。 */
private const val MAX_COLUMNS = 4

/** 榜单卡宽度：三列时的单格宽，横向滚动时右侧露出下一张，提示还能滑。 */
private val RANK_CARD_WIDTH: Dp = Spacing.xxl * 3 + Spacing.lg

/** 占位行摆几张：一行三张与真实榜单首屏一致，换数据时高度不变。 */
private const val RANK_PLACEHOLDER_CELLS = 3
@Composable
private fun PlaceholderBlock(modifier: Modifier) {
    // 用全站统一的呼吸骨架：一块静止灰和「加载失败」长得一样
    SkeletonBlock(modifier = modifier)
}

/** 热度榜空窗期占位：尺寸与一行卡片一致，数据到了原地替换，下面区块不会跳。 */
@Composable
fun RankRowPlaceholder() {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = Spacing.lg),
        horizontalArrangement = Arrangement.spacedBy(Spacing.sm),
    ) {
        repeat(RANK_PLACEHOLDER_CELLS) {
            Column(modifier = Modifier.width(RANK_CARD_WIDTH)) {
                PlaceholderBlock(modifier = Modifier.aspectRatio(POSTER_RATIO))
                Spacer(Modifier.height(Spacing.xs))
                PlaceholderBlock(
                    modifier = Modifier
                        .fillMaxWidth(0.82f)
                        .height(Spacing.md),
                )
                Spacer(Modifier.height(Spacing.xxs))
                PlaceholderBlock(
                    modifier = Modifier
                        .fillMaxWidth(0.5f)
                        .height(Spacing.sm),
                )
            }
        }
    }
}

/** 猜你喜欢空窗期占位：一整行海报格，高度按当前列数算。 */
@Composable
fun PosterRowsPlaceholder(columns: Int) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = Spacing.lg),
        horizontalArrangement = Arrangement.spacedBy(Spacing.sm),
    ) {
        repeat(columns.coerceIn(1, MAX_COLUMNS)) {
            PlaceholderBlock(
                modifier = Modifier
                    .weight(1f)
                    .aspectRatio(POSTER_RATIO),
            )
        }
    }
}

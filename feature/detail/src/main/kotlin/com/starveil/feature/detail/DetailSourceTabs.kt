package com.starveil.feature.detail

import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.text.style.TextOverflow
import com.starveil.core.designsystem.component.SectionHeader
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.Motion
import com.starveil.core.designsystem.token.Spacing
import com.starveil.core.model.PlaySource

/**
 * 播放源标签（旧页 TabLayout）。
 *
 * 源是"线路"概念，不是清晰度：选中只换选集列表，不重新拉详情。
 * 指示条是一次 [Motion.MediumMs]（200ms）的淡入淡出，选中项文字颜色同步渐变，
 * 与排行榜分段控件同一套手感（`RankPeriodTabs.kt`）。
 *
 * 多源同剧合并后：
 * - 退役线路（服务端保留的 `urls=[]` 行）不渲染，否则点进去是一屏空选集；
 * - 只剩一条可播线路时整块不渲染，单线路没有"切换"可言；
 * - 选中下标仍是 `playSources` 里的原始下标（[PlaySource.index]），过滤不重排；
 * - 从观看记录带进来的选中项可能在屏幕外，自动滚进视口；
 * - 两条线路同名时补线路标识，避免出现两个一模一样的 Tab。
 */
@Composable
internal fun DetailSourceTabs(
    sources: List<PlaySource>,
    selectedIndex: Int,
    onSelect: (Int) -> Unit,
) {
    val visible = remember(sources) { sources.filter { it.episodes.isNotEmpty() } }
    if (visible.size <= 1) return
    val labels = remember(visible) { sourceTabLabels(visible) }
    val listState = rememberLazyListState()
    val selectedPosition = visible.indexOfFirst { it.index == selectedIndex }
    LaunchedEffect(selectedPosition) {
        if (selectedPosition < 0) return@LaunchedEffect
        // 只在选中项不在视口内时滚：点一个已经看得见的 Tab 时整排横向跳一下很突兀
        val onScreen = listState.layoutInfo.visibleItemsInfo.any { it.index == selectedPosition }
        if (!onScreen) listState.animateScrollToItem(selectedPosition)
    }
    Column(modifier = Modifier.padding(top = Spacing.sm)) {
        SectionHeader(title = "播放源")
        LazyRow(
            state = listState,
            modifier = Modifier.fillMaxWidth(),
            contentPadding = PaddingValues(horizontal = Spacing.pageHorizontal),
            horizontalArrangement = Arrangement.spacedBy(Spacing.lg),
        ) {
            itemsIndexed(visible, key = { _, source -> source.index }) { position, source ->
                SourceTab(
                    name = labels[position],
                    selected = source.index == selectedIndex,
                    onClick = { onSelect(source.index) },
                )
            }
        }
    }
}

/**
 * Tab 文案：默认用线路显示名（`show`，缺配置回落 `from`）。
 *
 * 合并后不同来源可能给出同一个显示名，此时补 `·线路标识`；标识也撞了再补序号，
 * 保证标签可区分——两个一模一样的 Tab 用户没法选。
 */
internal fun sourceTabLabels(sources: List<PlaySource>): List<String> {
    val names = sources.map { it.name.ifBlank { it.code.ifBlank { DEFAULT_SOURCE_NAME } } }
    val duplicated = names.groupingBy { it }.eachCount().filterValues { it > 1 }.keys
    val used = mutableSetOf<String>()
    return names.mapIndexed { position, name ->
        var label = if (name in duplicated) {
            val code = sources[position].code
            if (code.isNotBlank()) "$name·$code" else "$name·线路 ${position + 1}"
        } else {
            name
        }
        if (!used.add(label)) {
            label = "$label·${sources[position].index + 1}"
            used.add(label)
        }
        label
    }
}

/** 单个源：文字 + 下方 2dp 指示条。指示条用 drawBehind 画，宽度天然等于文字宽。 */
@Composable
private fun SourceTab(
    name: String,
    selected: Boolean,
    onClick: () -> Unit,
) {
    val emphasis by animateFloatAsState(
        targetValue = if (selected) 1f else 0f,
        animationSpec = Motion.medium,
        label = "detailSourceIndicator",
    )
    val idle = starveilExtraColors.textMuted
    val active = MaterialTheme.colorScheme.onSurface
    val indicator = MaterialTheme.colorScheme.primary
    Box(
        modifier = Modifier
            // 去掉默认 ripple：深色页上点击会出现一块半透明方框，和文字下划线重复
            .clickable(
                interactionSource = remember { MutableInteractionSource() },
                indication = null,
                onClick = onClick,
            )
            .padding(vertical = Spacing.sm),
    ) {
        Column(
            modifier = Modifier.padding(bottom = INDICATOR_HEIGHT + Spacing.xs),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Text(
                text = name,
                style = MaterialTheme.typography.labelLarge,
                color = lerp(idle, active, emphasis.coerceIn(0f, 1f)),
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
        Box(
            modifier = Modifier
                .matchParentSize()
                .drawBehind {
                    val bar = INDICATOR_HEIGHT.toPx()
                    drawRect(
                        color = indicator.copy(alpha = emphasis.coerceIn(0f, 1f)),
                        topLeft = Offset(0f, size.height - bar),
                        size = Size(size.width, bar),
                    )
                },
        )
    }
}

/** 源名可能为空，此时显示「默认」（旧页 `newTab()` 同样兜底）。 */
private const val DEFAULT_SOURCE_NAME = "默认"

/** 指示条高度：2dp，来自间距令牌。 */
private val INDICATOR_HEIGHT = Spacing.xxs

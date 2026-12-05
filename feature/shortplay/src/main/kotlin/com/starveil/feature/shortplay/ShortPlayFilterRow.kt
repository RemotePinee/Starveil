package com.starveil.feature.shortplay

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.relocation.BringIntoViewRequester
import androidx.compose.foundation.relocation.bringIntoViewRequester
import androidx.compose.foundation.rememberScrollState
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import com.starveil.core.designsystem.component.horizontalEdgeFade
import com.starveil.core.designsystem.component.rememberEdgeFade
import com.starveil.core.designsystem.interaction.hapticClick
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.AppShape
import com.starveil.core.designsystem.token.Motion
import com.starveil.core.designsystem.token.Spacing
import com.starveil.core.model.ShortPlayType

/**
 * 短剧分类页单行横向筛选条。
 *
 * 两级筛选统一走克制的柔底强调色小圆角标签（`primaryContainer` + `onPrimaryContainer` +
 * [AppShape.small]），圆角与下方海报卡片同源，左边缘与海报左缘（16dp）严格齐平；
 * 避免一行实心高饱和色块与另一行柔底标签上下打架，也避免未选中项切换时抖动。
 */
@Composable
internal fun ShortPlayFilterRow(
    categories: List<ShortPlayType>,
    selectedTypeId: Int,
    onSelect: (Int) -> Unit,
    modifier: Modifier = Modifier,
) {
    val scrollState = rememberScrollState()
    val fade = rememberEdgeFade(scrollState, FILTER_EDGE_FADE)
    Box(
        modifier = modifier
            .fillMaxWidth()
            .height(FILTER_ROW_HEIGHT)
            .horizontalEdgeFade(fade, FILTER_EDGE_FADE, starveilExtraColors.fadeMask),
        contentAlignment = Alignment.CenterStart,
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .horizontalScroll(scrollState)
                // 与下方三列海报共享同一条 16dp 左右基准线，选中标签左缘与海报严丝合缝对齐。
                .padding(horizontal = Spacing.lg),
            horizontalArrangement = Arrangement.spacedBy(Spacing.xs),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            categories.forEach { type ->
                val isSelected = type.id == selectedTypeId
                val anchor = remember(type.id) { BringIntoViewRequester() }
                LaunchedEffect(selectedTypeId) {
                    if (isSelected) anchor.bringIntoView()
                }
                ShortPlayFilterChip(
                    label = type.name.ifBlank { ALL_CATEGORY_LABEL },
                    selected = isSelected,
                    onClick = { onSelect(type.id) },
                    modifier = Modifier.bringIntoViewRequester(anchor),
                )
            }
        }
    }
}

@Composable
private fun ShortPlayFilterChip(
    label: String,
    selected: Boolean,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val scheme = MaterialTheme.colorScheme
    val container by animateColorAsState(
        targetValue = if (selected) scheme.primaryContainer else Color.Transparent,
        animationSpec = tween(durationMillis = Motion.ShortMs),
        label = "shortplay-filter-bg",
    )
    val content by animateColorAsState(
        targetValue = if (selected) scheme.onPrimaryContainer else starveilExtraColors.textMuted,
        animationSpec = tween(durationMillis = Motion.ShortMs),
        label = "shortplay-filter-fg",
    )
    Box(
        modifier = modifier
            .clip(AppShape.small)
            .background(container)
            .semantics { this.selected = selected }
            .hapticClick(onClick = onClick)
            .padding(horizontal = Spacing.sm, vertical = Spacing.xxs),
        contentAlignment = Alignment.Center,
    ) {
        Text(
            text = label,
            style = MaterialTheme.typography.titleMedium,
            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
            color = content,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

/** 单行筛选高度（28dp）：紧贴 16sp 文字与 2dp 上下留白，两行合并读作紧凑一组。 */
private val FILTER_ROW_HEIGHT: Dp = Spacing.xl + Spacing.xs

/** 边缘渐隐宽度收敛到页面左右留白（16dp），不吞掉最后一个可见词。 */
private val FILTER_EDGE_FADE: Dp = Spacing.lg

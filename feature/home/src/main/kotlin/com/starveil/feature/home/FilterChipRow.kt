package com.starveil.feature.home

import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.relocation.BringIntoViewRequester
import androidx.compose.foundation.relocation.bringIntoViewRequester
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.sp
import com.starveil.core.designsystem.interaction.hapticClick
import com.starveil.core.designsystem.component.horizontalEdgeFade
import com.starveil.core.designsystem.component.rememberEdgeFade
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.AppShape
import com.starveil.core.designsystem.token.Spacing

/**
 * 一行筛选项。
 */
@Composable
internal fun FilterChipRow(row: FilterRow, onSelect: (FilterKind, String) -> Unit) {
    // 不摆左侧维度名：选项自己就说明了是什么，省下的宽度全给选项
    val scrollState = rememberScrollState()
    // 强度从滚动位置直接派生：布局一量完就是正确值，切分类后不会有 200ms 的淡入延迟
    val fade = rememberEdgeFade(scrollState, EDGE_FADE)
    Box(
        modifier = Modifier
            .fillMaxWidth()
            // 固定行高：既给两侧渐隐一个确定画布，也避免 SubcomposeLayout 的固有尺寸问题
            .height(FilterRowHeight)
            // 擦在整行外层：挂到单个 chip 上会把每颗胶囊的左右边缘都啃掉
            .horizontalEdgeFade(fade, EDGE_FADE, starveilExtraColors.fadeMask),
    ) {
        // 每项按文字自己的宽度排，间距固定 → 中间不出现被列宽撑出来的空档
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .horizontalScroll(scrollState)
                .padding(horizontal = Spacing.lg),
            horizontalArrangement = Arrangement.spacedBy(Spacing.xs),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            row.options.forEach { option ->
                val isSelected = option.value == row.selected
                val anchor = remember { BringIntoViewRequester() }
                // 一级分类行：点亮的那一项自动滚进可视区。
                // 选中二级分类后父分类会被点亮，它可能正停在屏幕外——
                // 只"选中"不锚点，用户看不到自己被定位到了哪。
                LaunchedEffect(row.kind, row.selected) {
                    if (row.kind == FilterKind.TYPE && isSelected) {
                        anchor.bringIntoView()
                    }
                }
                FilterChip(
                    label = option.label,
                    selected = isSelected,
                    onClick = { onSelect(row.kind, option.value) },
                    modifier = Modifier.bringIntoViewRequester(anchor),
                )
            }
        }
    }
}

/**
 * 筛选项。只有选中项套胶囊底，其余是纯文字——参考片库页的做法：
 * 一屏里要并排五六行，满屏色块会把下面的海报压下去。
 */
@Composable
private fun FilterChip(
    label: String,
    selected: Boolean,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    if (selected) {
        Surface(
            shape = AppShape.full,
            color = MaterialTheme.colorScheme.primary,
            modifier = modifier
                .clip(AppShape.full)
                .hapticClick(onClick = onClick),
        ) {
            ChipLabel(label = label, selected = true)
        }
    } else {
        Box(
            modifier = modifier
                .clip(AppShape.full)
                .hapticClick(onClick = onClick),
        ) {
            ChipLabel(label = label, selected = false)
        }
    }
}

@Composable
private fun ChipLabel(label: String, selected: Boolean) {
    Text(
        text = label,
        // 用正文档而不是 bodyLarge：一行六个维度叠起来，再大一档就压迫
        style = MaterialTheme.typography.bodyMedium,
        fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
        color = if (selected) {
            MaterialTheme.colorScheme.onPrimary
        } else {
            starveilExtraColors.textMuted
        },
        maxLines = 1,
        overflow = TextOverflow.Ellipsis,
        // 不撑满列槽：胶囊跟着文字走，位置由外层排列决定
        modifier = Modifier.padding(horizontal = Spacing.sm, vertical = Spacing.xxs),
    )
}

/** 筛选行高度：胶囊 + 上下留白，同时给两侧渐隐一个确定的画布高度。 */
internal val FilterRowHeight: Dp = Spacing.xxl + Spacing.xxs

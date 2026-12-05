package com.starveil.feature.shortplay

import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.semantics.clearAndSetSemantics
import com.starveil.core.designsystem.interaction.HapticKind
import com.starveil.core.designsystem.interaction.rememberHaptics
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.AppShape
import com.starveil.core.designsystem.token.IconSize
import com.starveil.core.designsystem.token.Motion
import com.starveil.core.designsystem.token.Spacing
import com.starveil.core.model.ShortPlayType

/** 搜索展开时顶栏其余元素轻微内收的终点缩放值，制造前后景深层次。 */
private const val HEADER_CHROME_MIN_SCALE = 0.94f

/** 顶部条的全部输入：分类条 + 菜单/搜索状态；打包传入是为了压住参数个数。 */
internal data class ShortPlayHeaderUi(
    val categories: List<ShortPlayType>,
    val selectedTypeId: Int,
    val onMenu: () -> Unit,
    val onTypeSelect: (Int) -> Unit,
    val locked: Boolean,
    val expansion: Float,
    /** 连续页位置（`pager.currentPage + currentPageOffsetFraction`）：下划线跟手指走。 */
    val progress: (() -> Float)? = null,
    val search: ShortPlaySearchState = ShortPlaySearchState(),
)

/**
 * 顶部：菜单图标 + 横滑分类条 + 形态变化搜索条。
 *
 * 分类条保持自身 48dp 行高并在 56dp 顶栏内垂直居中，确保文字中线与左右图标中线对齐、
 * 下划线自然垂在文字下方；搜索展开时由同一枚搜索节点原地拉伸为玻璃药丸，底下的导航行
 * 同步淡出微缩而不发生重排抖动。
 */
@Composable
internal fun ShortPlayHeader(ui: ShortPlayHeaderUi, modifier: Modifier = Modifier) {
    // 复用 design system 的触感封装（与后台、其它页同一套降级规则），不再另写 View 调用
    val haptics = rememberHaptics()
    val morph by animateFloatAsState(
        targetValue = if (ui.search.expanded) 1f else 0f,
        animationSpec = spring(
            dampingRatio = Motion.SpringDampingRatio,
            stiffness = Motion.SpringStiffness,
        ),
        label = "shortplay-search-morph",
    )
    BoxWithConstraints(
        modifier = modifier
            .fillMaxWidth()
            .graphicsLayer {
                val progress = ui.expansion.coerceIn(0f, 1f)
                translationY = -Spacing.rowHeight.toPx() * progress
                alpha = 1f - progress
            }
            .statusBarsPadding()
            .heightIn(min = Spacing.rowHeight)
            // 整体下移一档：贴住状态栏会让图标和分类条显得被切掉一截。
            .padding(start = Spacing.sm, top = Spacing.sm, end = Spacing.sm),
        contentAlignment = Alignment.CenterEnd,
    ) {
        val navEnabled = !ui.locked && !ui.search.expanded
        HeaderNavigationRow(
            ui = ui,
            morph = morph,
            navEnabled = navEnabled,
            onMenuClick = {
                haptics(HapticKind.Tick)
                ui.onMenu()
            },
            modifier = Modifier.align(Alignment.CenterStart),
        )
        ShortPlaySearchBar(
            state = ui.search,
            morphProgress = morph,
            maxWidth = maxWidth,
            onPressed = { haptics(HapticKind.Tick) },
        )
    }
}

@Composable
private fun HeaderNavigationRow(
    ui: ShortPlayHeaderUi,
    morph: Float,
    navEnabled: Boolean,
    onMenuClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val clamped = morph.coerceIn(0f, 1f)
    val chromeAlpha = headerChromeFade(clamped)
    val chromeScale = 1f + (HEADER_CHROME_MIN_SCALE - 1f) * clamped
    val semanticsModifier = if (ui.search.expanded) Modifier.clearAndSetSemantics {} else Modifier
    Row(
        modifier = modifier
            .fillMaxWidth()
            .graphicsLayer {
                alpha = chromeAlpha
                scaleX = chromeScale
                scaleY = chromeScale
                translationX = -Spacing.md.toPx() * clamped
            }
            .then(semanticsModifier),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        HeaderMenuButton(enabled = navEnabled, onClick = onMenuClick)
        // 分类条自身已固定为 layout.height（48dp），不再额外套 56dp 的 heightIn：
        // 避免文字行顶在 56dp 盒子上沿，确保文字中线与左右图标中线齐平、下划线垂在字下。
        ShortPlayCategoryRow(
            categories = ui.categories,
            selectedTypeId = ui.selectedTypeId,
            enabled = navEnabled,
            onSelect = ui.onTypeSelect,
            progress = ui.progress,
            modifier = Modifier
                .weight(1f)
                .padding(horizontal = Spacing.sm),
        )
        // 为右侧常态搜索图标留出固定槽位：展开搜索药丸时底下的分类条宽度不变，零重排抖动。
        Spacer(Modifier.size(SearchBarHeight))
    }
}

/** 整页唯一进分类页的入口：37dp 触控区包 27dp 图标，压在视频上也看得清。 */
@Composable
private fun HeaderMenuButton(enabled: Boolean, onClick: () -> Unit) {
    Box(
        modifier = Modifier
            .size(IconSize.xl)
            .clip(AppShape.small)
            .clickable(enabled = enabled, onClickLabel = "打开短剧分类", onClick = onClick),
        contentAlignment = Alignment.Center,
    ) {
        // 红果那种「上长、中短、下长」的三条圆头横线：图标库里的 List/Rows 都是
        // 等长三条，形状对不上，直接画。
        val lineColor = starveilExtraColors.onImage
        Canvas(Modifier.size(IconSize.md + Spacing.xxs)) {
            // 线宽 3dp、线长只占 72%，端点圆头：太宽会读成"横条"，不像菜单。
            val stroke = (Spacing.xxs + Spacing.hairline).toPx()
            val long = size.width * 0.72f
            val short = size.width * 0.44f
            val ys = listOf(size.height * 0.22f, size.height * 0.5f, size.height * 0.78f)
            val widths = listOf(long, short, long)
            ys.forEachIndexed { index, y ->
                drawLine(
                    color = lineColor,
                    start = Offset(0f, y),
                    end = Offset(widths[index], y),
                    strokeWidth = stroke,
                    cap = StrokeCap.Round,
                )
            }
        }
    }
}

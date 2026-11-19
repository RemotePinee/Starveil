package com.starveil.core.designsystem.component

import androidx.compose.foundation.ScrollState
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.BlendMode
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.CompositingStrategy
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.Dp

/*
	横向滚动容器的两端渐隐。

	为什么不是 animateFloatAsState：
	渐隐表达的是「这一头还有没有内容」，它是滚动状态的直接函数，不是一次状态切换动画。
	包一层动画之后，首帧布局完成、canScrollForward 刚变 true 时还要再花 MediumMs（200ms）
	才淡到 1——用户看到的就是「渐隐慢半拍出现」，而手指下的滚动是即时的，两者对不上。
	这里改成从滚动位置直接派生强度：布局一量完就是正确值，滚动时逐帧跟随。

	为什么用 BlendMode.DstOut 而不是盖一层背景渐变：
	这些容器可能压在封面、剧照、彩色底上，任何纯色蒙版都会露出一块斑。
	DstOut 只吃 alpha 通道，把内容本身擦成透明，透出来的是容器底下的真实画面。
*/

/**
 * 两端渐隐的强度。0 = 完全不擦，1 = 擦到最淡。
 *
 * 两端独立：滚到最左时 [start] 为 0、[end] 为 1；两边都能滚时都是 1。
 */
@Immutable
data class EdgeFade(val start: Float = 0f, val end: Float = 0f) {
    internal val any: Boolean get() = start > 0f || end > 0f
}

/**
 * 普通滚动容器（`rememberScrollState` + `horizontalScroll`）的渐隐强度。
 *
 * 强度按「还能滚多远」除以渐隐宽度收敛：滚到端头之前就开始变淡，端头正好为 0，
 * 所以到头那一刻不会「啪」一下消失。
 */
@Composable
fun rememberEdgeFade(scrollState: ScrollState, edge: Dp): EdgeFade {
    // 分母兜底成 1px：edge 传 0 会让除法变成 NaN，整块内容直接画不出来
    val edgePx = with(LocalDensity.current) { edge.toPx() }.coerceAtLeast(1f)
    val start by remember(scrollState, edgePx) {
        derivedStateOf { (scrollState.value / edgePx).coerceIn(0f, 1f) }
    }
    val end by remember(scrollState, edgePx) {
        derivedStateOf {
            val remaining = scrollState.maxValue - scrollState.value
            (remaining / edgePx).coerceIn(0f, 1f)
        }
    }
    return EdgeFade(start = start, end = end)
}

/**
 * Lazy 列表的渐隐强度。
 *
 * 这里只给 0/1 两档：LazyList 的「还剩多少像素」要把可见项位置拼起来算，
 * 为了一个渐隐宽度付出这个代价不值得；布尔值一样是即时的，只是没有端头渐弱。
 */
@Composable
fun rememberEdgeFade(listState: LazyListState): EdgeFade {
    val start by remember(listState) {
        derivedStateOf { if (listState.canScrollBackward) 1f else 0f }
    }
    val end by remember(listState) {
        derivedStateOf { if (listState.canScrollForward) 1f else 0f }
    }
    return EdgeFade(start = start, end = end)
}

/**
 * 按 [fade] 把内容两端擦成透明。
 *
 * 必须挂在**滚动容器的外层**：挂到单个卡片上，每张卡的左右边缘都会被啃掉一块。
 * 强度会随重组刷新，所以不要把它包在 `remember` 里缓存 Modifier。
 */
fun Modifier.horizontalEdgeFade(fade: EdgeFade, edge: Dp, mask: Color): Modifier =
    this
        // DstOut 需要一个独立图层：不隔离的话会连底下的内容一起擦穿
        .graphicsLayer { compositingStrategy = CompositingStrategy.Offscreen }
        .then(
            Modifier.drawWithContent {
                drawContent()
                if (!fade.any) return@drawWithContent
                drawEdgeFades(fade, edge.toPx(), mask)
            },
        )

/** 擦除两端；宽度上限是容器的一半，避免两侧渐变叠在一起把中间擦空。 */
private fun DrawScope.drawEdgeFades(fade: EdgeFade, edgePx: Float, mask: Color) {
    val width = edgePx.coerceAtMost(size.width / 2f)
    if (width <= 0f) return
    if (fade.start > 0f) {
        drawRect(
            brush = Brush.horizontalGradient(
                listOf(mask.copy(alpha = fade.start), Color.Transparent),
                startX = 0f,
                endX = width,
            ),
            size = Size(width, size.height),
            blendMode = BlendMode.DstOut,
        )
    }
    if (fade.end > 0f) {
        drawRect(
            brush = Brush.horizontalGradient(
                listOf(Color.Transparent, mask.copy(alpha = fade.end)),
                startX = size.width - width,
                endX = size.width,
            ),
            topLeft = Offset(size.width - width, 0f),
            size = Size(width, size.height),
            blendMode = BlendMode.DstOut,
        )
    }
}

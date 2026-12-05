package com.starveil.feature.shortplay

import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.lerp
import com.adamglin.PhosphorIcons
import com.adamglin.phosphoricons.Bold
import com.adamglin.phosphoricons.Regular
import com.adamglin.phosphoricons.bold.MagnifyingGlass
import com.adamglin.phosphoricons.regular.MagnifyingGlass
import com.adamglin.phosphoricons.regular.X
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.AppShape
import com.starveil.core.designsystem.token.IconSize
import com.starveil.core.designsystem.token.Spacing

/** 收起与展开共用的高度：与分类条同高（48dp），垂直居中后与左右图标同轴。 */
internal val SearchBarHeight: Dp = Spacing.rowHeight - Spacing.sm

/** 放大镜从独立图标收敛为输入框前置图标时的缩放比（25dp → 20dp）。 */
private const val ICON_EXPANDED_SCALE = 0.80f

/** 药丸展开到 35% 之后再浮现输入区与关闭按钮，避免窄胶囊阶段把文字挤扁。 */
private const val CONTENT_REVEAL_START = 0.35f

/** 收起阶段低于此进度后移除输入框节点，常态下不持有焦点或多余组合节点。 */
private const val MORPH_ACTIVE_THRESHOLD = 0.02f

/** 顶栏菜单与分类条在搜索展开时的淡出倍率：在药丸扫过文字前先优雅退场。 */
private const val CHROME_FADE_RATE = 2.2f

/** 关闭图标旋入的起始角度：随胶囊展开轻旋归位，收起时反向收回。 */
private const val CLOSE_START_ROTATION = -45f

/** 输入区与关闭按钮的显现进度：前段留给图标与玻璃胶囊形变，后段平滑浮现。 */
internal fun searchContentReveal(morphProgress: Float): Float =
    ((morphProgress.coerceIn(0f, 1f) - CONTENT_REVEAL_START) / (1f - CONTENT_REVEAL_START))
        .coerceIn(0f, 1f)

/** 顶栏其余元素（菜单 + 分类条）在搜索形变时的透明度。 */
internal fun headerChromeFade(morphProgress: Float): Float =
    (1f - morphProgress.coerceIn(0f, 1f) * CHROME_FADE_RATE).coerceIn(0f, 1f)

/**
 * 剧场页的形态变化搜索条。
 *
 * 常态是右侧一枚无底色的加粗放大镜（与左侧菜单、中间分类文字同轴）；点击后由同一节点
 * 原地向右向左延展为半透明玻璃药丸，放大镜随胶囊左缘平滑滑至输入区左侧并细化缩放，
 * 输入框与关闭键在胶囊撑开后淡入；收起时原路收回为一个图标，没有独立弹窗突兀覆盖。
 */
@Composable
internal fun ShortPlaySearchBar(
    state: ShortPlaySearchState,
    morphProgress: Float,
    maxWidth: Dp,
    modifier: Modifier = Modifier,
    onPressed: () -> Unit = {},
) {
    val clamped = morphProgress.coerceIn(0f, 1f)
    val glass = starveilExtraColors.imageGlass
    val pillWidth = lerp(SearchBarHeight, maxWidth.coerceAtLeast(SearchBarHeight), clamped)
    val contentAlpha = searchContentReveal(clamped)
    val keyboard = LocalSoftwareKeyboardController.current

    LaunchedEffect(state.expanded) {
        if (!state.expanded) keyboard?.hide()
    }

    Box(
        modifier = modifier
            .width(pillWidth)
            .height(SearchBarHeight)
            .clip(AppShape.full)
            .drawBehind { drawRect(color = glass, alpha = clamped) }
            .border(Spacing.hairline, glass.copy(alpha = glass.alpha * clamped), AppShape.full)
            .clickable(
                enabled = !state.expanded && state.enabled,
                interactionSource = remember { MutableInteractionSource() },
                indication = null,
                onClickLabel = "搜索短剧",
                onClick = {
                    onPressed()
                    state.onExpandedChange(true)
                },
            ),
        contentAlignment = Alignment.CenterStart,
    ) {
        MorphingSearchIcon(progress = clamped)
        if (state.expanded || clamped > MORPH_ACTIVE_THRESHOLD) {
            SearchMorphInput(
                input = SearchMorphInputState(
                    expanded = state.expanded,
                    query = state.query,
                    reveal = contentAlpha,
                ),
                onQueryChange = state.onQueryChange,
                onCloseClick = {
                    onPressed()
                    if (state.query.isNotEmpty()) state.onQueryChange("") else state.onDismiss()
                },
            )
        }
    }
}

/** 放大镜本体：始终锚在胶囊左缘 48dp 槽位中心，随胶囊伸缩在左右两端平滑滑动并细化线宽。 */
@Composable
private fun MorphingSearchIcon(progress: Float) {
    val scale = 1f + (ICON_EXPANDED_SCALE - 1f) * progress
    val tint = starveilExtraColors.onImage
    Box(
        modifier = Modifier
            .size(SearchBarHeight)
            .graphicsLayer {
                scaleX = scale
                scaleY = scale
            },
        contentAlignment = Alignment.Center,
    ) {
        if (progress < 1f) {
            Icon(
                imageVector = PhosphorIcons.Bold.MagnifyingGlass,
                contentDescription = null,
                tint = tint,
                modifier = Modifier
                    .size(IconSize.md)
                    .graphicsLayer { alpha = 1f - progress },
            )
        }
        if (progress > 0f) {
            Icon(
                imageVector = PhosphorIcons.Regular.MagnifyingGlass,
                contentDescription = null,
                tint = tint,
                modifier = Modifier
                    .size(IconSize.md)
                    .graphicsLayer { alpha = progress },
            )
        }
    }
}

/** 输入区渲染所需的最小快照，收成对象避免函数参数触及 detekt 上限。 */
private data class SearchMorphInputState(
    val expanded: Boolean,
    val query: String,
    val reveal: Float,
)

@Composable
private fun SearchMorphInput(
    input: SearchMorphInputState,
    onQueryChange: (String) -> Unit,
    onCloseClick: () -> Unit,
) {
    val extra = starveilExtraColors
    val textStyle = MaterialTheme.typography.bodyMedium.copy(color = extra.onImage)
    val focusRequester = remember { FocusRequester() }
    val keyboard = LocalSoftwareKeyboardController.current

    LaunchedEffect(input.expanded) {
        if (input.expanded) {
            focusRequester.requestFocus()
            keyboard?.show()
        }
    }

    Row(
        modifier = Modifier
            .fillMaxSize()
            .padding(start = SearchBarHeight - Spacing.xs, end = Spacing.xs)
            .graphicsLayer {
                alpha = input.reveal
                translationX = Spacing.md.toPx() * (1f - input.reveal)
            },
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(Spacing.xs),
    ) {
        Box(modifier = Modifier.weight(1f), contentAlignment = Alignment.CenterStart) {
            if (input.query.isEmpty()) {
                Text(
                    text = "搜索短剧",
                    style = MaterialTheme.typography.bodyMedium,
                    color = extra.onImageFaint,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            BasicTextField(
                value = input.query,
                onValueChange = onQueryChange,
                singleLine = true,
                textStyle = textStyle,
                cursorBrush = SolidColor(extra.onImage),
                keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
                keyboardActions = KeyboardActions(),
                modifier = Modifier.fillMaxSize().focusRequester(focusRequester),
                decorationBox = { inner ->
                    Box(contentAlignment = Alignment.CenterStart) { inner() }
                },
            )
        }
        Box(
            modifier = Modifier
                .size(SearchBarHeight - Spacing.sm)
                .clip(AppShape.full)
                .clickable(
                    enabled = input.expanded,
                    interactionSource = remember { MutableInteractionSource() },
                    indication = null,
                    onClickLabel = if (input.query.isNotEmpty()) "清空搜索词" else "收起搜索",
                    onClick = onCloseClick,
                ),
            contentAlignment = Alignment.Center,
        ) {
            Icon(
                imageVector = PhosphorIcons.Regular.X,
                contentDescription = null,
                tint = extra.onImage,
                modifier = Modifier
                    .size(IconSize.sm)
                    .graphicsLayer { rotationZ = CLOSE_START_ROTATION * (1f - input.reveal) },
            )
        }
    }
}

/** 顶部形态变化搜索条的外部状态。 */
internal data class ShortPlaySearchState(
    val expanded: Boolean = false,
    val query: String = "",
    val enabled: Boolean = true,
    val onExpandedChange: (Boolean) -> Unit = {},
    val onQueryChange: (String) -> Unit = {},
    val onDismiss: () -> Unit = {},
)

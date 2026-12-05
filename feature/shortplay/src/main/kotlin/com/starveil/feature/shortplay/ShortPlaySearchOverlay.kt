package com.starveil.feature.shortplay

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.tween
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import com.adamglin.PhosphorIcons
import com.adamglin.phosphoricons.Regular
import com.adamglin.phosphoricons.regular.CaretRight
import com.starveil.core.designsystem.component.PosterImage
import com.starveil.core.designsystem.mirrorIconInRtl
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.AppShape
import com.starveil.core.designsystem.token.IconSize
import com.starveil.core.designsystem.token.Motion
import com.starveil.core.designsystem.token.Spacing
import com.starveil.core.model.ShortPlay

/** 玻璃面板底层深色压暗：保证白字在亮视频画面上依然清晰，深浅主题一致。 */
private const val GLASS_PANEL_SCRIM_ALPHA = 0.72f

/** 叠加在深底上的玻璃光泽：与上方搜索药丸的 `imageGlass` 同源，透出柔雾质感。 */
private const val GLASS_PANEL_TINT_ALPHA = 0.45f

private val CANDIDATE_POSTER_WIDTH: Dp = Spacing.xxl + Spacing.md
private val CANDIDATE_POSTER_HEIGHT: Dp = Spacing.xxl + Spacing.xl + Spacing.xs

/**
 * 剧场页搜索候选玻璃面板：与顶部形态变化后的搜索药丸同材质（半透明深色玻璃 + 1dp 玻璃细边 +
 * 24dp 大圆角呼应胶囊弧度），紧贴药丸正下方展开并贴合键盘上方可用高度。
 */
@Composable
internal fun ShortPlaySearchCandidates(
    visible: Boolean,
    query: String,
    candidates: List<ShortPlay>,
    onPick: (ShortPlay) -> Unit,
    modifier: Modifier = Modifier,
) {
    AnimatedVisibility(
        visible = visible && candidates.isNotEmpty(),
        enter = fadeIn(tween(Motion.MediumMs, easing = Motion.emphasized)) +
            expandVertically(
                animationSpec = tween(Motion.MediumMs, easing = Motion.emphasized),
                expandFrom = Alignment.Top,
            ),
        exit = fadeOut(tween(Motion.ShortMs)) +
            shrinkVertically(
                animationSpec = tween(Motion.ShortMs),
                shrinkTowards = Alignment.Top,
            ),
        modifier = modifier,
    ) {
        GlassCandidateList(query = query, candidates = candidates, onPick = onPick)
    }
}

@Composable
private fun GlassCandidateList(
    query: String,
    candidates: List<ShortPlay>,
    onPick: (ShortPlay) -> Unit,
) {
    val extra = starveilExtraColors
    LazyColumn(
        modifier = Modifier
            .fillMaxWidth()
            .clip(AppShape.extraLarge)
            .drawBehind {
                drawRect(color = extra.scrimStrong, alpha = GLASS_PANEL_SCRIM_ALPHA)
                drawRect(color = extra.imageGlass, alpha = GLASS_PANEL_TINT_ALPHA)
            }
            .border(Spacing.hairline, extra.imageGlass, AppShape.extraLarge),
        contentPadding = PaddingValues(vertical = Spacing.xs),
    ) {
        items(items = candidates, key = { play -> play.id }) { play ->
            CandidateRow(play = play, query = query, onPick = onPick)
        }
    }
}

@Composable
private fun CandidateRow(play: ShortPlay, query: String, onPick: (ShortPlay) -> Unit) {
    val extra = starveilExtraColors
    val highlighted = remember(play.title, query, extra.accent) {
        highlightTitle(title = play.title, query = query, accent = extra.accent)
    }
    val meta = remember(play.categoryParent, play.category, play.episodeCount) {
        candidateMetaText(play)
    }
    val blurb = play.blurb?.trim().orEmpty()
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clickable { onPick(play) }
            .padding(horizontal = Spacing.md, vertical = Spacing.sm),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(Spacing.md),
    ) {
        PosterImage(
            url = play.cover,
            contentDescription = null,
            modifier = Modifier
                .width(CANDIDATE_POSTER_WIDTH)
                .height(CANDIDATE_POSTER_HEIGHT),
            shape = AppShape.small,
        )
        Column(
            modifier = Modifier.weight(1f),
            verticalArrangement = Arrangement.spacedBy(Spacing.xxs),
        ) {
            Text(
                text = highlighted,
                style = MaterialTheme.typography.bodyMedium,
                fontWeight = FontWeight.Medium,
                color = extra.onImage,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            if (meta.isNotEmpty()) {
                Text(
                    text = meta,
                    style = MaterialTheme.typography.labelSmall,
                    color = extra.onImageSubtle,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            if (blurb.isNotEmpty()) {
                Text(
                    text = blurb,
                    style = MaterialTheme.typography.labelSmall,
                    color = extra.onImageFaint,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
        Icon(
            imageVector = PhosphorIcons.Regular.CaretRight,
            contentDescription = null,
            tint = extra.onImageFaint,
            modifier = Modifier.size(IconSize.sm).mirrorIconInRtl(),
        )
    }
}

/** 高亮标题中命中的搜索词（忽略大小写），未命中或关键词为空时保持原样。 */
internal fun highlightTitle(title: String, query: String, accent: Color): AnnotatedString {
    val needle = query.trim()
    if (needle.isEmpty() || title.isEmpty()) return AnnotatedString(title)
    val style = SpanStyle(color = accent, fontWeight = FontWeight.SemiBold)
    return buildAnnotatedString {
        append(title)
        var cursor = 0
        while (cursor < title.length) {
            val found = title.indexOf(needle, startIndex = cursor, ignoreCase = true)
            if (found < 0) break
            addStyle(style, start = found, end = found + needle.length)
            cursor = found + needle.length
        }
    }
}

/** 候选行元信息：依次拼父分类、子分类与非零集数，不显示"共0集"。 */
internal fun candidateMetaText(play: ShortPlay): String = listOfNotNull(
    play.categoryParent?.trim()?.takeIf { it.isNotEmpty() },
    play.category?.trim()?.takeIf { it.isNotEmpty() },
    "共${play.episodeCount}集".takeIf { play.episodeCount > 0 },
).distinct().joinToString(" · ")

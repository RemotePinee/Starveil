@file:Suppress("MatchingDeclarationName")

package com.starveil.feature.player

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.asPaddingValues
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import com.adamglin.PhosphorIcons
import com.adamglin.phosphoricons.Bold
import com.adamglin.phosphoricons.Regular
import com.adamglin.phosphoricons.bold.ArrowLeft
import com.adamglin.phosphoricons.bold.ChatCenteredDots
import com.adamglin.phosphoricons.bold.ChatCenteredSlash
import com.adamglin.phosphoricons.bold.PictureInPicture
import com.adamglin.phosphoricons.bold.Airplay
import com.starveil.core.designsystem.mirrorIconInRtl
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.IconSize
import com.starveil.core.designsystem.token.Spacing

/**
 * 顶栏动作项的集合：弹幕开关 + 投屏 + 画中画。
 *
 * 投屏胶囊的出现与否、连接态都从这里下发，让 [PlayerTopBar] 保持纯布局。
 */
@Immutable
@Suppress("MatchingDeclarationName")
internal class TopActions(
    val danmuEnabled: Boolean,
    val onToggleDanmu: () -> Unit,
    val castAvailable: Boolean = false,
    val castConnected: Boolean = false,
    val onCastClick: () -> Unit = {},
    /** 系统画中画：Android 8.0 以下不显示。 */
    val pipAvailable: Boolean = false,
    /** 进画中画：由 app 层装配（MainActivity.enterPlayerPip），feature 拿不到 Activity。 */
    val onEnterPip: () -> Unit = {},
    val showBack: Boolean = true,
)

/**
 * 顶栏：返回 + 两行标题 + 弹幕开关 + 投屏 + 画中画。
 *
 * 顶栏整体压一道自上而下的渐隐，图标才在任何画面上都立得住；渐隐只是装饰，
 * 点击区仍交给各按钮自己。沉浸态（横屏全屏）才吃状态栏 inset，竖屏/小窗沿用页面内边距。
 */
@Composable
internal fun PlayerTopBar(
    title: String,
    subtitle: String,
    actions: TopActions,
    onBack: () -> Unit,
    modifier: Modifier = Modifier,
    applyInsets: Boolean = false,
) {
    val topPadding = if (applyInsets) {
        androidx.compose.foundation.layout.WindowInsets.statusBars.asPaddingValues().calculateTopPadding()
    } else {
        Spacing.none
    }
    // 全屏（沉浸）时四周都松一档：横屏没有状态栏高度可吃，只靠 inset 会让图标贴到屏幕上沿；
    // 竖屏与内嵌播放器仍用紧凑内边距（尺寸小，边距再大就挤了）。
    val horizontalPadding = if (applyInsets) Spacing.xl else Spacing.xs
    // 内嵌 16:9 时也给一点顶距：标题贴着画面边缘会显得被裁掉半行
    val extraTopPadding = if (applyInsets) Spacing.md else Spacing.sm
    Box(
        modifier = modifier
            .fillMaxWidth()
            .background(
                Brush.verticalGradient(
                    listOf(
                        MaterialTheme.colorScheme.scrim.copy(alpha = TOP_SCRIM_ALPHA),
                        Color.Transparent,
                    ),
                ),
            )
            .padding(top = topPadding + extraTopPadding),
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = horizontalPadding, vertical = Spacing.xs),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            if (actions.showBack) {
                ChromeIconButton(
                    icon = PhosphorIcons.Bold.ArrowLeft,
                    description = "返回",
                    onClick = onBack,
                    tint = starveilExtraColors.onImage,
                    glass = false,
                    mirrorRtl = true,
                    // 与右侧三颗同档：左上比右上重一档会读成"两个系统"
                    iconSize = IconSize.chromeAction,
                )
                Spacer(Modifier.width(Spacing.xs))
            }
            TitleBlock(title = title, subtitle = subtitle, modifier = Modifier.weight(1f))
            DanmuIconButton(actions = actions)
            // 三颗之间留 8dp：29dp 图标加 36dp 点击区本身已有内边距，
            // 再用 4dp 会把三颗挤成一串，读起来像同一个复合图标
            if (actions.castAvailable) {
                Spacer(Modifier.width(Spacing.sm))
                CastIconButton(actions = actions)
            }
            if (actions.pipAvailable) {
                Spacer(Modifier.width(Spacing.sm))
                PipIconButton(actions = actions)
            }
        }
    }
}

/** 两行标题：主标题吃满剩余宽度，第二行没内容时整行不占位。 */
@Composable
private fun TitleBlock(title: String, subtitle: String, modifier: Modifier = Modifier) {
    Column(modifier = modifier) {
        Text(
            text = title,
            // 集数/片名是这一行里唯一的信息，压着画面读，比正文大一档才立得住
            style = MaterialTheme.typography.titleLarge.copy(fontWeight = FontWeight.Bold),
            color = starveilExtraColors.onImage,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
        if (subtitle.isNotBlank()) {
            Text(
                text = subtitle,
                style = MaterialTheme.typography.labelMedium,
                color = starveilExtraColors.onImage.copy(alpha = 0.7f),
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
    }
}

/** 投屏：连上电视后图标提到主色。不带文字与背景，和弹幕/画中画同一档。 */
@Composable
private fun CastIconButton(actions: TopActions, modifier: Modifier = Modifier) {
    val tint = if (actions.castConnected) {
        MaterialTheme.colorScheme.primary
    } else {
        starveilExtraColors.textMuted
    }
    ChromeIconButton(
        // 三颗同一视觉：都是"圆角矩形轮廓"——Airplay 屏+向上三角 / 方口气泡 / 大框套小框
        icon = PhosphorIcons.Bold.Airplay,
        description = if (actions.castConnected) "断开投屏" else "投屏",
        onClick = actions.onCastClick,
        tint = tint,
        glass = false,
        iconSize = IconSize.chromeAction,
        modifier = modifier,
    )
}

/**
 * 弹幕开关：开启时用皮肤主色，关闭时降到弱化色。
 *
 * 图标用 ChatTeardropDots：弹幕是"评论气泡"不是字幕，圆角气泡也比方角的好认。
 */
@Composable
private fun DanmuIconButton(actions: TopActions, modifier: Modifier = Modifier) {
    val tint = if (actions.danmuEnabled) {
        MaterialTheme.colorScheme.primary
    } else {
        starveilExtraColors.textFaint
    }
    ChromeIconButton(
        icon = if (actions.danmuEnabled) {
            PhosphorIcons.Bold.ChatCenteredDots
        } else {
            PhosphorIcons.Bold.ChatCenteredSlash
        },
        description = if (actions.danmuEnabled) "关闭弹幕" else "开启弹幕",
        onClick = actions.onToggleDanmu,
        tint = tint,
        // 与投屏/画中画一致：顶栏只留图标，不画圆底（圆底会把三颗图标画成"按钮矩阵"）
        glass = false,
        iconSize = IconSize.chromeAction,
        modifier = modifier,
    )
}


/**
 * 画中画：进全局小窗（方案 B，悬浮窗）。
 *
 * Activity / 悬浮窗权限在 feature 层够不到（feature 不能依赖 `:app`），
 * 由 app 层在 CompositionLocal 里挂一个"进小窗"的动作，这里读出来调。
 */
@Composable
private fun PipIconButton(actions: TopActions, modifier: Modifier = Modifier) {
    // feature 拿不到 Activity，进小窗的动作由 app 层装配进来（见 TopActions.onEnterPip）
    val enterPip = actions.onEnterPip
    ChromeIconButton(
        icon = PhosphorIcons.Bold.PictureInPicture,
        description = "画中画",
        onClick = { enterPip() },
        tint = starveilExtraColors.textMuted,
        glass = false,
        iconSize = IconSize.chromeAction,
        modifier = modifier,
    )
}

/** 顶栏渐隐强度：比底栏弱一档，标题区不需要那么暗。 */
private const val TOP_SCRIM_ALPHA = 0.45f

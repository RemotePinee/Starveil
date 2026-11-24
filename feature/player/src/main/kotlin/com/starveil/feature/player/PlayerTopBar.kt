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
import com.adamglin.phosphoricons.Fill
import com.adamglin.phosphoricons.bold.ArrowLeft
import com.adamglin.phosphoricons.fill.Airplay
import com.adamglin.phosphoricons.fill.ChatCenteredDots
import com.adamglin.phosphoricons.fill.ChatCenteredSlash
import com.adamglin.phosphoricons.fill.PictureInPicture
import com.starveil.core.designsystem.mirrorIconInRtl
import com.starveil.core.designsystem.starveilExtraColors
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
            .padding(top = topPadding),
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = Spacing.xs, vertical = Spacing.xs),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            ChromeIconButton(
                icon = PhosphorIcons.Bold.ArrowLeft,
                description = "返回",
                onClick = onBack,
                tint = MaterialTheme.colorScheme.onBackground,
                glass = false,
                mirrorRtl = true,
            )
            Spacer(Modifier.width(Spacing.xs))
            TitleBlock(title = title, subtitle = subtitle, modifier = Modifier.weight(1f))
            DanmuIconButton(actions = actions)
            if (actions.castAvailable) {
                Spacer(Modifier.width(Spacing.xs))
                CastIconButton(actions = actions)
            }
            if (actions.pipAvailable) {
                Spacer(Modifier.width(Spacing.xs))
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
            style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.Bold),
            color = MaterialTheme.colorScheme.onBackground,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
        if (subtitle.isNotBlank()) {
            Text(
                text = subtitle,
                style = MaterialTheme.typography.labelMedium,
                color = starveilExtraColors.textMuted,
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
        icon = PhosphorIcons.Fill.Airplay,
        description = if (actions.castConnected) "断开投屏" else "投屏",
        onClick = actions.onCastClick,
        tint = tint,
        glass = false,
        modifier = modifier,
    )
}

/**
 * 弹幕开关：开启时用皮肤主色，关闭时降到弱化色。
 *
 * 图标用 ChatCenteredDots——弹幕更接近"滚动的评论气泡"，不是字幕。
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
            PhosphorIcons.Fill.ChatCenteredDots
        } else {
            PhosphorIcons.Fill.ChatCenteredSlash
        },
        description = if (actions.danmuEnabled) "关闭弹幕" else "开启弹幕",
        onClick = actions.onToggleDanmu,
        tint = tint,
        glass = false,
        modifier = modifier,
    )
}

/**
 * 画中画：进系统小窗。
 *
 * Activity 的 enterPictureInPictureMode 在 feature 层够不到（feature 不能依赖 :app），
 * 由 app 层在 CompositionLocal 里挂一个"进画中画"的动作，这里读出来调。
 */
@Composable
private fun PipIconButton(actions: TopActions, modifier: Modifier = Modifier) {
    // feature 拿不到 Activity，进画中画的动作由 app 层装配进来（见 TopActions.onEnterPip）
    val enterPip = actions.onEnterPip
    ChromeIconButton(
        icon = PhosphorIcons.Fill.PictureInPicture,
        description = "画中画",
        onClick = { enterPip() },
        tint = starveilExtraColors.textMuted,
        glass = false,
        modifier = modifier,
    )
}

/** 顶栏渐隐强度：比底栏弱一档，标题区不需要那么暗。 */
private const val TOP_SCRIM_ALPHA = 0.45f

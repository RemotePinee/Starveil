package com.starveil.feature.user

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.runtime.remember
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import coil3.compose.AsyncImage
import com.starveil.core.designsystem.component.StarveilDefaultAvatar
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.AppShape
import com.starveil.core.designsystem.token.Spacing

/**
 * 头像块：头像、昵称、副标题、会员标签。
 *
 * 整块可点，去处由 :app 注入的 [onLoginClick] 决定：未登录跳登录页，已登录跳「个人资料」。
 * 不按登录态关掉点击——已登录用户也想点头像看自己的资料。
 */
@Composable
internal fun UserProfileBlock(
    state: UserCenterUiState,
    onLoginClick: () -> Unit,
) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            // 这块区域本身没有容器形状，默认 ripple 会画出一整块半透明矩形，
            // 视觉上像"点出了个背景"。头像与文字自己足够表达可点，这里去掉指示层。
            .clickable(
                interactionSource = remember { MutableInteractionSource() },
                indication = null,
                onClick = onLoginClick,
            )
            .padding(vertical = Spacing.xs),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(Spacing.lg),
    ) {
        ProfileAvatar(
            avatarUrl = state.avatarUrl,
            contentDescription = if (state.isLoggedIn) state.displayName else "未登录",
        )
        val pendingIdentity = state.isPendingDeviceIdentity()
        Column(
            modifier = Modifier
                .weight(WEIGHT_FULL)
                .heightIn(min = PROFILE_CONTENT_MIN_HEIGHT),
            verticalArrangement = Arrangement.spacedBy(Spacing.xxs, Alignment.CenterVertically),
        ) {
            if (pendingIdentity) {
                ProfileLinePlaceholder(
                    measureText = PLACEHOLDER_TITLE,
                    style = MaterialTheme.typography.titleLarge,
                    widthFraction = TITLE_SKELETON_FRACTION,
                    barHeight = Spacing.lg,
                )
                ProfileLinePlaceholder(
                    measureText = PLACEHOLDER_SUBTITLE,
                    style = MaterialTheme.typography.bodySmall,
                    widthFraction = SUBTITLE_SKELETON_FRACTION,
                    barHeight = Spacing.md,
                )
            } else {
                Text(
                    text = if (state.isLoggedIn) "Hello，${state.displayName}" else "Hello，登录 / 注册",
                    style = MaterialTheme.typography.titleLarge,
                    fontWeight = FontWeight.SemiBold,
                    color = MaterialTheme.colorScheme.onSurface,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                Text(
                    text = if (state.isLoggedIn) state.subtitle else "登录后同步收藏、观看记录与会员权益",
                    style = MaterialTheme.typography.bodySmall,
                    color = starveilExtraColors.textMuted,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            // 未登录与已登录统一保留第 3 行固定槽位：保证上方两行昵称/副标题基线完全不动，
            // 登出/重登不会上下跳动，资料到位后原地绘角标。
            Box(
                modifier = Modifier.height(BADGE_LINE_HEIGHT),
                contentAlignment = Alignment.CenterStart,
            ) {
                if (state.isLoggedIn && state.profile != null) {
                    MembershipLine(state = state)
                }
            }
        }
    }
}

private fun UserCenterUiState.isPendingDeviceIdentity(): Boolean {
    if (!isLoggedIn || profile != null) return false
    return session?.nickName.isNullOrBlank()
}

/** 弱网下资料未到时的等高占位条：用透明文本撑出精确行高，避免先闪原始设备号再换成昵称。 */
@Composable
private fun ProfileLinePlaceholder(
    measureText: String,
    style: TextStyle,
    widthFraction: Float,
    barHeight: Dp,
) {
    Box(contentAlignment = Alignment.CenterStart) {
        Text(
            text = measureText,
            style = style,
            maxLines = 1,
            modifier = Modifier
                .alpha(ALPHA_INVISIBLE)
                .clearAndSetSemantics {},
        )
        Box(
            modifier = Modifier
                .fillMaxWidth(widthFraction)
                .height(barHeight)
                .clip(AppShape.small)
                .background(MaterialTheme.colorScheme.onSurface.copy(alpha = SKELETON_ALPHA)),
        )
    }
}

@Composable
private fun MembershipLine(state: UserCenterUiState) {
    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(Spacing.xs),
    ) {
        StatusBadge(
            text = if (state.isMember) BADGE_MEMBER else BADGE_NOT_MEMBER,
            highlighted = state.isMember,
        )
        if (state.isMember) {
            Text(
                text = state.memberExpiryLabel,
                style = MaterialTheme.typography.labelSmall,
                color = starveilExtraColors.textFaint,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
    }
}
@Composable
private fun StatusBadge(text: String, highlighted: Boolean) {
    val color = if (highlighted) starveilExtraColors.brandGold else starveilExtraColors.textFaint
    val background = if (highlighted) {
        starveilExtraColors.brandGold.copy(alpha = BADGE_ALPHA)
    } else {
        starveilExtraColors.chipBackground
    }
    Text(
        text = text,
        style = MaterialTheme.typography.labelSmall,
        fontWeight = FontWeight.Medium,
        color = color,
        maxLines = 1,
        modifier = Modifier
            .clip(AppShape.full)
            .background(background)
            .padding(horizontal = Spacing.sm, vertical = Spacing.xxs),
    )
}

@Composable
private fun ProfileAvatar(avatarUrl: String?, contentDescription: String) {
    Box(
        modifier = Modifier
            .size(PROFILE_AVATAR)
            .clip(AppShape.full)
            .background(MaterialTheme.colorScheme.onSurface.copy(alpha = AVATAR_ALPHA)),
        contentAlignment = Alignment.Center,
    ) {
        StarveilDefaultAvatar(contentDescription = contentDescription)
        if (avatarUrl != null) {
            AsyncImage(
                model = avatarUrl,
                contentDescription = contentDescription,
                modifier = Modifier.fillMaxSize(),
                contentScale = ContentScale.Crop,
            )
        }
    }
}

private val PROFILE_AVATAR = Spacing.xxl * 2
/** 固定右侧文字区最小高度（76dp），覆盖登录态 3 行高度，避免登出/重登时头部区上下跳动。 */
private val PROFILE_CONTENT_MIN_HEIGHT = PROFILE_AVATAR + Spacing.md
/** 第 3 行会员角标槽位固定高度（24dp），防止角标加载出来把上方两行文字顶上去。 */
private val BADGE_LINE_HEIGHT = Spacing.xl
private const val AVATAR_ALPHA = 0.16f
private const val BADGE_ALPHA = 0.18f
private const val ALPHA_INVISIBLE = 0f
private const val SKELETON_ALPHA = 0.14f
private const val TITLE_SKELETON_FRACTION = 0.52f
private const val SUBTITLE_SKELETON_FRACTION = 0.72f
private const val PLACEHOLDER_TITLE = "Hello，占位"
private const val PLACEHOLDER_SUBTITLE = "占位副标题"
private const val BADGE_MEMBER = "会员"
private const val BADGE_NOT_MEMBER = "未开通会员"
private const val WEIGHT_FULL = 1f


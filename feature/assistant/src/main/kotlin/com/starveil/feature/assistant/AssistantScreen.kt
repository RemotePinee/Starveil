package com.starveil.feature.assistant

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import com.adamglin.PhosphorIcons
import com.adamglin.phosphoricons.Regular
import com.adamglin.phosphoricons.regular.ArrowLeft
import com.starveil.core.designsystem.mirrorIconInRtl
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.AppShape
import com.starveil.core.designsystem.token.IconSize
import com.starveil.core.designsystem.token.Spacing

/**
 * AI 找片页（壳）。
 *
 * 本轮只交付路由与页面骨架：入口等 owner 的 Lottie 调 `HomeActions.onAssistant`，
 * 结果卡片等 Ui设计稿，数据等后端 assistant 接口契约。骨架先保证：
 * - 从 `:app` 导航进来能返回，不留一个不可关的页面；
 * - 页面只用设计令牌，不硬编码颜色/尺寸；
 * - 不引入任何新依赖。
 */
@Composable
fun AssistantRoute(
    onBack: () -> Unit,
    modifier: Modifier = Modifier,
) {
    AssistantScreen(onBack = onBack, modifier = modifier)
}

@Composable
private fun AssistantScreen(
    onBack: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(
        modifier = modifier
            .fillMaxSize()
            .background(MaterialTheme.colorScheme.background)
            .statusBarsPadding(),
    ) {
        AssistantHeader(onBack = onBack)
        Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
            Text(
                text = "AI 找片即将上线",
                style = MaterialTheme.typography.bodyMedium,
                color = starveilExtraColors.textMuted,
            )
        }
    }
}

@Composable
private fun AssistantHeader(onBack: () -> Unit) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = Spacing.lg, vertical = Spacing.sm),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(Spacing.md),
    ) {
        Surface(
            onClick = onBack,
            shape = AppShape.full,
            color = starveilExtraColors.chipBackground,
            modifier = Modifier.size(Spacing.xxl + Spacing.sm),
        ) {
            Box(contentAlignment = Alignment.Center) {
                Icon(
                    imageVector = PhosphorIcons.Regular.ArrowLeft,
                    contentDescription = "返回",
                    tint = MaterialTheme.colorScheme.onBackground,
                    modifier = Modifier.size(IconSize.item).mirrorIconInRtl(),
                )
            }
        }
        Text(
            text = "AI 找片",
            style = MaterialTheme.typography.titleMedium,
            color = MaterialTheme.colorScheme.onBackground,
        )
    }
}

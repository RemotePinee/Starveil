package com.starveil.app.navigation

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.tween
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.slideOutHorizontally
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.navigation.NavHostController
import com.starveil.core.designsystem.token.Motion

/**
 * 页面层与 dock 的叠放顺序。
 *
 * 普通页面：dock 在下面一层，铺满整屏的二级页会把它盖住——dock 不需要自己做显隐。
 * 短剧页：视频要铺到 dock 后面，dock 压在上面。
 */
@Composable
internal fun ShellLayers(
    dockOnTop: Boolean,
    pages: @Composable () -> Unit,
    dock: @Composable () -> Unit,
) {
    Box(Modifier.fillMaxSize()) {
        if (dockOnTop) {
            pages()
            dock()
        } else {
            dock()
            pages()
        }
    }
}

/**
 * dock 层：贴屏幕底，属于 tab 容器。
 *
 * 不做「有就画、没有就 return」的硬切：从 tab 页进二级页时，dock 和 tab 页一起
 * 横向滑出（同长 Motion.TabSwitchMs、同缓动 emphasized），返回时一起滑回。
 * dock 是 tab 容器的一部分，不是钉在屏幕上、等新页面来盖的一层——
 * 后者在页面只滑走一半时会让 dock 孤立地留在原地，视觉上就是一顿。
 */
@Composable
internal fun DockLayer(navController: NavHostController, state: AppShellState, visible: Boolean) {
    AnimatedVisibility(
        visible = visible,
        enter = slideInHorizontally(
            animationSpec = tween(durationMillis = Motion.TabSwitchMs, easing = Motion.emphasized),
            initialOffsetX = { width -> -width },
        ),
        exit = slideOutHorizontally(
            animationSpec = tween(durationMillis = Motion.TabSwitchMs, easing = Motion.emphasized),
            targetOffsetX = { width -> -width },
        ),
    ) {
        Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.BottomCenter) {
            AppBottomBar(navController, state)
        }
    }
}

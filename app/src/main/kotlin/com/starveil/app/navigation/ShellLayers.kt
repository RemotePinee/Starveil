package com.starveil.app.navigation

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.navigation.NavHostController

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
 * **始终绘制，不按当前路由显隐。**
 *
 * 二级页（详情 / 播放）是铺满整屏的，由它盖住 dock，所以 dock 不需要自己消失。
 * 一旦按路由硬切，进详情页那一帧会出现「dock 先消失、页面还没盖上来」的空档，
 * 底下露出页面的一个缝——这就是点卡片时看到的那一下闪。
 *
 * 短剧页反过来：视频铺到 dock 之后，dock 压在上面（由 ShellLayers 的叠放顺序决定，
 * 这里不参与）。
 */
@Composable
internal fun DockLayer(navController: NavHostController, state: AppShellState) {
    Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.BottomCenter) {
        AppBottomBar(navController, state)
    }
}

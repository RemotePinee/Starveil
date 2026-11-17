package com.starveil.feature.home

import androidx.compose.foundation.layout.padding
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import com.starveil.core.designsystem.LocalDockInset
import com.starveil.core.designsystem.token.Spacing
import kotlinx.coroutines.flow.Flow

/**
 * 首页一次性提示的宿主（下拉刷新失败等）。
 *
 * 单独成文件是为了不把 `HomeScreen.kt` 顶过 450 行：这里只做"收消息 → 弹 Snackbar"，
 * 不碰首页状态。消息走 `Channel`（[HomeViewModel.messages]）而不是 UiState——状态里的
 * 一句话会在旋转屏幕、回到前台时重新弹一次。
 *
 * 提示要抬到底栏之上：底栏是浮在页面上的，被它盖住等于没有提示。
 */
@Composable
internal fun HomeMessageHost(messages: Flow<String>, modifier: Modifier = Modifier) {
    val hostState = remember { SnackbarHostState() }
    LaunchedEffect(messages) {
        messages.collect { text -> hostState.showSnackbar(text) }
    }
    SnackbarHost(
        hostState = hostState,
        modifier = modifier.padding(bottom = LocalDockInset.current + Spacing.md),
    )
}

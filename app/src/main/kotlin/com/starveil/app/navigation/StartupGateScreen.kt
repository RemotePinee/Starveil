package com.starveil.app.navigation

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.Button
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.style.TextAlign
import com.adamglin.PhosphorIcons
import com.adamglin.phosphoricons.Regular
import com.adamglin.phosphoricons.regular.ArrowsClockwise
import com.adamglin.phosphoricons.regular.CloudSlash
import com.starveil.core.designsystem.component.StarveilLoadingScreen
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.IconSize
import com.starveil.core.designsystem.token.Spacing

/**
 * 启动门：拿到启动配置之前不创建 AppShell，也不画默认底栏。
 *
 * 加载中给转圈；失败给可重试的整页提示。这里只处理「没有可用配置」的情况，
 * 有进程内缓存时 rememberStartupLoad 会直接 Ready，不会经过本页。
 */
@Composable
internal fun StartupGateScreen(load: StartupLoad, onRetry: () -> Unit) {
    Surface(modifier = Modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
        when (load) {
            is StartupLoad.Loading -> StarveilLoadingScreen(message = "正在连接服务器")
            is StartupLoad.Failed -> StartupFailure(message = load.message, onRetry = onRetry)
            is StartupLoad.Ready -> Unit
        }
    }
}

@Composable
private fun StartupFailure(message: String, onRetry: () -> Unit) {
    Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
        Column(
            modifier = Modifier.padding(horizontal = Spacing.xxl),
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.Center,
        ) {
            Icon(
                imageVector = PhosphorIcons.Regular.CloudSlash,
                contentDescription = null,
                tint = starveilExtraColors.textFaint,
                modifier = Modifier.size(IconSize.lg),
            )
            Text(
                text = "暂时无法连接服务器",
                style = MaterialTheme.typography.titleMedium,
                color = MaterialTheme.colorScheme.onBackground,
                textAlign = TextAlign.Center,
                modifier = Modifier.padding(top = Spacing.md),
            )
            Text(
                text = message,
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                textAlign = TextAlign.Center,
                modifier = Modifier.padding(top = Spacing.sm),
            )
            Spacer(modifier = Modifier.height(Spacing.xl))
            Button(onClick = onRetry) {
                Icon(
                    imageVector = PhosphorIcons.Regular.ArrowsClockwise,
                    contentDescription = null,
                    modifier = Modifier.size(IconSize.sm),
                )
                Text(
                    text = "重新连接",
                    style = MaterialTheme.typography.labelMedium,
                    modifier = Modifier.padding(start = Spacing.xs),
                )
            }
        }
    }
}

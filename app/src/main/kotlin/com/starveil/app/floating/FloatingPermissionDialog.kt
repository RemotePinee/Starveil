package com.starveil.app.floating

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import com.starveil.core.designsystem.component.StarveilDialog
import com.starveil.core.designsystem.token.AppShape
import com.starveil.core.designsystem.token.Spacing

/**
 * 悬浮窗权限请求引导弹窗（与 B站 样式与逻辑对齐）。
 *
 * 方案 B 核心要求：若用户未开启悬浮窗权限，弹出引导弹窗询问用户；
 * 点「是」跳转系统设置；点「否」取消；若下次再次点击小窗图标，依然弹窗提示。
 */
@Composable
fun FloatingPermissionDialog(
    onDismiss: () -> Unit,
    onConfirm: () -> Unit,
) {
    StarveilDialog(
        onDismissRequest = onDismiss,
        showClose = false,
    ) {
        Spacer(Modifier.height(Spacing.xs))
        Text(
            text = "小窗播放视频需要在应用设置中开启悬浮窗权限，是否前往开启权限？",
            style = MaterialTheme.typography.bodyLarge.copy(fontWeight = FontWeight.Medium),
            color = MaterialTheme.colorScheme.onSurface,
            textAlign = TextAlign.Center,
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = Spacing.sm),
        )
        Spacer(Modifier.height(Spacing.xl))
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(Spacing.md),
        ) {
            OutlinedButton(
                onClick = onDismiss,
                modifier = Modifier.weight(1f),
                shape = AppShape.medium,
            ) {
                Text("否")
            }
            Button(
                onClick = onConfirm,
                modifier = Modifier.weight(1f),
                shape = AppShape.medium,
            ) {
                Text("是")
            }
        }
    }
}

package com.starveil.feature.user

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import com.adamglin.PhosphorIcons
import com.adamglin.phosphoricons.Regular
import com.adamglin.phosphoricons.regular.Scan
import com.adamglin.phosphoricons.regular.WarningCircle
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.AppShape
import com.starveil.core.designsystem.token.IconSize
import com.starveil.core.designsystem.token.Spacing

/**
 * 扫码登录确认弹窗。
 *
 * 设计成"授权登录"而不是普通 AlertDialog：
 * 顶部二维码图标 + 账号胶囊说明"谁要登录到哪里"，中间一条安全提示，
 * 主按钮只有一个（确认登录），取消退成文字按钮——减少误触，也让风险说明有位置。
 */
@Composable
fun ScanLoginDialog(
    accountName: String,
    onConfirm: () -> Unit,
    onDismiss: () -> Unit,
) {
    Dialog(
        onDismissRequest = onDismiss,
        properties = DialogProperties(
            // 自绘全屏遮罩与卡片宽度：默认 Dialog 会按平台宽度收缩，
            // 各家 ROM 上还会因为 adjustResize 让宿主页闪一下。
            usePlatformDefaultWidth = false,
            decorFitsSystemWindows = false,
        ),
    ) {
        Box(
            modifier = Modifier
                .fillMaxSize()
                .background(starveilExtraColors.scrimStrong.copy(alpha = SCRIM_ALPHA))
                .clickable(
                    interactionSource = remember { MutableInteractionSource() },
                    indication = null,
                    onClick = onDismiss,
                ),
            contentAlignment = Alignment.Center,
        ) {
            Surface(
                shape = AppShape.extraLarge,
                color = starveilExtraColors.surfaceCard,
                tonalElevation = Spacing.none,
                modifier = Modifier
                    .fillMaxWidth(0.88f)
                    .widthIn(max = Spacing.qrDialogMaxWidth),
            ) {
                Column(
                    modifier = Modifier.padding(horizontal = Spacing.lg, vertical = Spacing.xl),
                    horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.spacedBy(Spacing.sm),
                ) {
                    Box(
                        modifier = Modifier
                            .size(Spacing.qrIconBox)
                            .background(
                                color = MaterialTheme.colorScheme.primary.copy(alpha = QR_ICON_BG_ALPHA),
                                shape = AppShape.full,
                            ),
                        contentAlignment = Alignment.Center,
                    ) {
                        Icon(
                            imageVector = PhosphorIcons.Regular.Scan,
                            contentDescription = null,
                            tint = MaterialTheme.colorScheme.primary,
                            modifier = Modifier.size(IconSize.xl),
                        )
                    }
                    Text(
                        text = "扫码登录",
                        style = MaterialTheme.typography.labelSmall,
                        color = starveilExtraColors.textFaint,
                    )
                    Text(
                        text = "确认登录网页版？",
                        style = MaterialTheme.typography.headlineSmall,
                        fontWeight = FontWeight.SemiBold,
                        color = MaterialTheme.colorScheme.onSurface,
                        textAlign = TextAlign.Center,
                    )
                    Text(
                        text = if (accountName.isBlank()) "将使用当前账号登录网页端" else "将以「$accountName」登录网页端",
                        style = MaterialTheme.typography.bodyMedium,
                        color = starveilExtraColors.textMuted,
                        textAlign = TextAlign.Center,
                    )
                    Surface(
                        shape = AppShape.full,
                        color = starveilExtraColors.chipBackground,
                    ) {
                        Text(
                            text = "网页浏览器 · 仅本次有效",
                            style = MaterialTheme.typography.labelSmall,
                            color = starveilExtraColors.textMuted,
                            modifier = Modifier.padding(horizontal = Spacing.md, vertical = Spacing.xxs),
                        )
                    }
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .background(starveilExtraColors.chipBackground, AppShape.medium)
                            .padding(horizontal = Spacing.md, vertical = Spacing.sm),
                        horizontalArrangement = Arrangement.spacedBy(Spacing.xs),
                    ) {
                        Icon(
                            imageVector = PhosphorIcons.Regular.WarningCircle,
                            contentDescription = null,
                            tint = starveilExtraColors.brandGold,
                            modifier = Modifier.size(IconSize.sm),
                        )
                        Text(
                            text = "只在你本人发起扫码时确认。别人发来的二维码可能把你的账号登进对方浏览器。",
                            style = MaterialTheme.typography.labelSmall,
                            color = starveilExtraColors.textMuted,
                        )
                    }
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(top = Spacing.xxs),
                        horizontalArrangement = Arrangement.spacedBy(Spacing.sm),
                    ) {
                        Button(
                            onClick = onDismiss,
                            shape = AppShape.full,
                            colors = ButtonDefaults.buttonColors(
                                containerColor = starveilExtraColors.chipBackground,
                                contentColor = MaterialTheme.colorScheme.onSurface,
                            ),
                            modifier = Modifier.weight(WEIGHT_FULL),
                        ) {
                            Text(text = "取消", fontWeight = FontWeight.Medium)
                        }
                        Button(
                            onClick = onConfirm,
                            shape = AppShape.full,
                            colors = ButtonDefaults.buttonColors(
                                containerColor = MaterialTheme.colorScheme.primary,
                                contentColor = MaterialTheme.colorScheme.onPrimary,
                            ),
                            modifier = Modifier.weight(WEIGHT_FULL),
                        ) {
                            Text(text = "确认登录", fontWeight = FontWeight.SemiBold)
                        }
                    }
                }
            }
        }
    }
}

private const val WEIGHT_FULL = 1f
private const val QR_ICON_BG_ALPHA = 0.12f
/** 遮罩只压暗、不盖死：scrimStrong 本身是不透明底色，直接用会把整页变黑。 */
private const val SCRIM_ALPHA = 0.55f

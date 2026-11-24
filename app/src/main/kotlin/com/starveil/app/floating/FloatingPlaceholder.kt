package com.starveil.app.floating

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import coil3.compose.AsyncImage
import com.adamglin.PhosphorIcons
import com.adamglin.phosphoricons.Bold
import com.adamglin.phosphoricons.Fill
import com.adamglin.phosphoricons.Regular
import com.adamglin.phosphoricons.bold.CornersIn
import com.adamglin.phosphoricons.regular.PictureInPicture
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.IconSize
import com.starveil.core.designsystem.token.Spacing

/**
 * 当视频已在全局悬浮窗中播放时，详情页播放区域的占位层。
 *
 * 采用轻量磨砂底图 + 居中悬浮窗态指示 + 磨砂玻璃药丸轮廓按钮设计，点击任意位置或操作按钮均可一键恢复。
 * 强制应用暗色环境，确保在应用浅色模式下依然呈现高级统一的媒体暗场质感。
 */
@Composable
fun FloatingPlaceholder(
    title: String,
    modifier: Modifier = Modifier,
    poster: String? = null,
    onResumeClick: () -> Unit,
) {
    // 跟随应用当前明暗，不在这里另套一层暗色主题：
    // 占位层已经是 scrimStrong 压暗的媒体底，强制 dark 会让浅色皮肤下这一块突兀变黑。
    Box(
            modifier = modifier
                .fillMaxSize()
                .background(starveilExtraColors.scrimStrong)
                .clickable(onClick = onResumeClick),
            contentAlignment = Alignment.Center,
        ) {
            if (!poster.isNullOrBlank()) {
                AsyncImage(
                    model = poster,
                    contentDescription = null,
                    contentScale = ContentScale.Crop,
                    modifier = Modifier
                        .fillMaxSize()
                        .alpha(0.25f),
                )
            }
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .background(starveilExtraColors.scrimStrong.copy(alpha = 0.75f)),
            )
            PlaceholderContent(
                title = title,
                onResumeClick = onResumeClick,
            )
        }
    }

@Composable
private fun PlaceholderContent(
    title: String,
    onResumeClick: () -> Unit,
) {
    Column(
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
        modifier = Modifier.padding(Spacing.lg),
    ) {
        // 圆底靠底色分层，不再描边：项目里按钮/浮层一律不用边框区分层级
        Box(
            modifier = Modifier
                .size(Spacing.xxl + Spacing.sm)
                .background(starveilExtraColors.playerControlBackground, CircleShape),
            contentAlignment = Alignment.Center,
        ) {
            Icon(
                imageVector = PhosphorIcons.Regular.PictureInPicture,
                contentDescription = null,
                tint = starveilExtraColors.onImage,
                modifier = Modifier.size(IconSize.md),
            )
        }
        Spacer(Modifier.height(Spacing.sm))
        Text(
            text = "正在悬浮窗播放中",
            style = MaterialTheme.typography.titleSmall.copy(fontWeight = FontWeight.SemiBold),
            color = starveilExtraColors.onImage,
            textAlign = TextAlign.Center,
        )
        if (title.isNotBlank()) {
            Spacer(Modifier.height(Spacing.xxs))
            Text(
                text = title,
                style = MaterialTheme.typography.bodySmall,
                color = starveilExtraColors.onImageSubtle,
                textAlign = TextAlign.Center,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
        Spacer(Modifier.height(Spacing.md))
        ResumeButton(onClick = onResumeClick)
    }
}

@Composable
private fun ResumeButton(onClick: () -> Unit) {
    Surface(
        onClick = onClick,
        shape = CircleShape,
        color = starveilExtraColors.playerControlBackground,
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.Center,
            modifier = Modifier.padding(horizontal = Spacing.lg, vertical = Spacing.sm),
        ) {
            Icon(
                imageVector = PhosphorIcons.Bold.CornersIn,
                contentDescription = null,
                tint = starveilExtraColors.onImage,
                modifier = Modifier.size(IconSize.sm),
            )
            Spacer(Modifier.width(Spacing.xs))
            Text(
                text = "恢复此处播放",
                style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Medium),
                color = starveilExtraColors.onImage,
            )
        }
    }
}

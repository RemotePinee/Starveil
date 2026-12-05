package com.starveil.app.update

import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import com.starveil.app.BuildConfig
import com.starveil.app.R
import com.starveil.core.designsystem.component.StarveilDialog
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.AppShape
import com.starveil.core.designsystem.token.Spacing
import com.starveil.core.model.AppVersion


/**
 * 更新弹窗本体。
 *
 * 刻意**不给关闭入口**：`dismissOnBackPress/ClickOutside` 都是 false，
 * 也没有右上角 X。要退出只能用「稍后再说」，而它只在开始下载前存在；
 * 下载中整张卡片只剩进度，误触也没地方可去。
 */
@Composable
internal fun UpdateDialog(version: AppVersion, stage: UpdateStage, callbacks: UpdateCallbacks) {
    val downloading = stage is UpdateStage.Downloading || stage is UpdateStage.Installing
    // 自己画卡片而不用 StarveilDialog：徽标要"一半在框里、一半探出去"，
    // 必须有一个不裁剪的容器包住卡片，组件内的 DialogSurface 拿不到这一层。
    Dialog(
        onDismissRequest = {},
        properties = DialogProperties(
            dismissOnBackPress = false,
            dismissOnClickOutside = false,
            usePlatformDefaultWidth = false,
        ),
    ) {
        UpdateCard(version = version, stage = stage, downloading = downloading, callbacks = callbacks)
    }
}

/** 卡片 + 右上角徽标。徽标压在卡片外侧，靠 Box 默认不裁剪实现"探出去"。 */
@Composable
private fun UpdateCard(
    version: AppVersion,
    stage: UpdateStage,
    downloading: Boolean,
    callbacks: UpdateCallbacks,
) {
    Box(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = Spacing.xl),
        contentAlignment = Alignment.Center,
    ) {
        Box(
            modifier = Modifier
                .widthIn(max = Spacing.dialogMaxWidth)
                .fillMaxWidth()
                // 卡片本体：底与圆角先定，徽标作为底纹被同一圈圆角裁切，视觉上才是一张卡
                .clip(AppShape.extraLarge)
                .background(MaterialTheme.colorScheme.surface),
        ) {
            // 底纹徽标：放大到接近整卡宽、只露一角，压在最底层当"纸面花纹"用，
            // 不做角标——角标会从卡里跳出来，跟卡片不是一体。
            Image(
                painter = painterResource(R.drawable.update_badge),
                contentDescription = null,
                modifier = Modifier
                    .align(Alignment.TopEnd)
                    .fillMaxWidth(BADGE_WIDTH_FRACTION)
                    .aspectRatio(1f)
                    .offset(x = BADGE_BLEED_X, y = -BADGE_BLEED_Y)
                    // 顺时针歪一点：正着摆会被读成控件，歪着 + 低透明度才像卡面花纹
                    .rotate(BADGE_TILT)
                    .graphicsLayer { alpha = BADGE_ALPHA },
            )
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(
                        start = Spacing.xl,
                        end = Spacing.xl,
                        top = Spacing.xxl,
                        bottom = Spacing.xl,
                    ),
            ) {
                Text(
                    text = if (version.force) "需要更新后才能继续使用" else "发现新版本",
                    style = MaterialTheme.typography.headlineMedium,
                    color = MaterialTheme.colorScheme.onSurface,
                )
                Spacer(Modifier.height(Spacing.sm))
                Text(
                    text = "当前 ${BuildConfig.VERSION_NAME} → ${version.name}",
                    style = MaterialTheme.typography.bodySmall,
                    color = starveilExtraColors.textFaint,
                )
                if (version.changelog.isNotBlank()) {
                    Spacer(Modifier.height(Spacing.md))
                    ChangelogBlock(raw = version.changelog)
                }
                if (downloading) {
                    Spacer(Modifier.height(Spacing.lg))
                    DownloadStatus(stage = stage)
                }
                Spacer(Modifier.height(Spacing.xl))
                PrimaryCta(
                    text = ctaTextOf(stage),
                    // 下载中/安装中不给再点：重复入队会下两份包
                    enabled = stage is UpdateStage.Idle || stage is UpdateStage.Failed,
                    onClick = callbacks.onStartDownload,
                )
                if (!version.force && stage is UpdateStage.Idle) {
                    // 与主按钮拉开一档：两个动作贴太近，误触后就变成"稍后再看"
                    Spacer(Modifier.height(Spacing.lg))
                    Text(
                        text = "稍后再说",
                        style = MaterialTheme.typography.bodySmall,
                        color = starveilExtraColors.textFaint,
                        textAlign = TextAlign.Center,
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable(onClick = callbacks.onLater),
                    )
                }
            }
        }
    }
}

private fun ctaTextOf(stage: UpdateStage): String = when (stage) {
    UpdateStage.Idle -> "立即更新"
    UpdateStage.Failed -> "重试下载"
    is UpdateStage.Downloading -> "正在下载…"
    UpdateStage.Installing -> "正在安装…"
}

/** 更新说明区：按行完整展示，不做 maxLines 省略截断；内容很长时在限高容器内纵向滚动。 */
@Composable
private fun ChangelogBlock(raw: String) {
    val entries = raw.lines().map(String::trim).filter(String::isNotEmpty)
    if (entries.isEmpty()) return
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .heightIn(max = Spacing.dialogChangelogMaxHeight)
            .verticalScroll(rememberScrollState()),
        verticalArrangement = Arrangement.spacedBy(Spacing.xs),
    ) {
        entries.forEach { line ->
            Text(
                text = line,
                style = MaterialTheme.typography.bodyMedium.copy(lineHeight = CHANGELOG_LINE_HEIGHT),
                color = starveilExtraColors.textMuted,
            )
        }
    }
}

/** 下载中的状态：进度条 + 百分比。 */
@Composable
private fun DownloadStatus(stage: UpdateStage) {
    val fraction = (stage as? UpdateStage.Downloading)?.fraction
    Column(modifier = Modifier.fillMaxWidth()) {
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .height(Spacing.xs)
                .clip(AppShape.full)
                .background(starveilExtraColors.divider),
        ) {
            if (fraction != null) {
                Box(
                    modifier = Modifier
                        .fillMaxWidth(fraction)
                        .height(Spacing.xs)
                        .clip(AppShape.full)
                        .background(MaterialTheme.colorScheme.primary),
                )
            }
        }
        Spacer(Modifier.height(Spacing.sm))
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Text(
                text = if (stage is UpdateStage.Installing) "下载完成，正在安装" else "正在下载更新包",
                style = MaterialTheme.typography.bodySmall,
                color = starveilExtraColors.textMuted,
            )
            if (fraction != null && stage !is UpdateStage.Installing) {
                Text(
                    text = "${(fraction * 100).toInt()}%",
                    style = MaterialTheme.typography.bodySmall,
                    color = starveilExtraColors.textMuted,
                )
            }
        }
        if (stage !is UpdateStage.Installing) {
            Spacer(Modifier.height(Spacing.xs))
            Text(
                text = "下载过程中请不要关闭应用",
                style = MaterialTheme.typography.bodySmall,
                color = starveilExtraColors.textFaint,
            )
        }
    }
}

/** 手动检查的一句话结论：已是最新 / 检查失败。 */
@Composable
internal fun NoticeDialog(text: String, onDismiss: () -> Unit) {
    StarveilDialog(onDismissRequest = onDismiss) {
        Text(
            text = text,
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurface,
        )
        Spacer(Modifier.height(Spacing.lg))
        PrimaryCta(text = "知道了", enabled = true, onClick = onDismiss)
    }
}

@Composable
private fun PrimaryCta(text: String, enabled: Boolean, onClick: () -> Unit) {
    Box(
        modifier = Modifier
            .fillMaxWidth()
            .height(Spacing.controlTight)
            .clip(AppShape.full)
            .background(
                // 不可点时降到中性容器色：禁用态还挂着主色，看起来就是"能点"
                if (enabled) {
                    MaterialTheme.colorScheme.primary
                } else {
                    starveilExtraColors.surfaceCard
                },
            )
            .then(if (enabled) Modifier.clickable(onClick = onClick) else Modifier),
        contentAlignment = Alignment.Center,
    ) {
        Text(
            text = text,
            style = MaterialTheme.typography.titleMedium,
            color = if (enabled) {
                MaterialTheme.colorScheme.onPrimary
            } else {
                starveilExtraColors.textMuted
            },
        )
    }
}

/**
 * 底纹徽标：放大到接近整卡宽，只露一角，并顺时针歪 14°。
 *
 * 正着贴会像"另一个 UI 元素"；歪一点、压在卡外边、再调低不透明度，
 * 才会被读成纸面花纹而不是控件。
 */
private const val BADGE_WIDTH_FRACTION = 0.92f
private const val BADGE_TILT = 14f
private const val BADGE_ALPHA = 0.13f
private val BADGE_BLEED_X = Spacing.xxl
private val BADGE_BLEED_Y = Spacing.xxl * 2

private val CHANGELOG_LINE_HEIGHT = 22.sp

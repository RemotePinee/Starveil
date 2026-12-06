package com.starveil.feature.player

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.Dp
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.AppShape
import com.starveil.core.designsystem.token.IconSize
import com.starveil.core.designsystem.token.Spacing
import com.starveil.core.model.PlaybackPhase
import kotlinx.coroutines.delay
import androidx.compose.runtime.setValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.material3.Surface

/** 解析阶段：还没拿到播放地址，文案是"正在接入线路"。 */
private const val MSG_LOADING = "正在接入播放线路…"

/**
 * 已起播但没帧可画：这是缓冲，不是解析。
 *
 * 之前两种状态共用 MSG_LOADING，用户看到的是"一直在接入播放线路"，分不清是站点解析慢
 * 还是自己的网慢——排查和体感都差。
 */
private const val MSG_BUFFERING = "缓冲中…"

private const val MSG_PARSE_FAILED = "线路解析失败，请重试"

private const val MSG_RETRY = "重试"

/** 缓冲卡死时的提示：不报错、不重开线路，只给用户一个"重试"的出口。 */
private const val MSG_STALLED = "线路没有响应"

/** 卡片的补充说明：把"没响应"翻译成用户能判断的处境。 */
private const val MSG_STALLED_HINT = "网络波动，或这条线路暂时不可用"

/** 重试按钮的进行态文案与反馈时长。 */
private const val MSG_RETRYING = "重新连接中…"
private const val MSG_SWITCH_LINE = "换线路"
private const val STALLED_RETRY_FEEDBACK_MS = 2_000L

/** 主按钮最小宽度：短文案也能撑成一块完整的 CTA。 */
private val MinActionWidth: Dp = Spacing.xxl * 4

/**
 * 三态覆盖层：解析中 / 全部线路失败 / 试看拦截。播放中不覆盖，避免挡住画面。
 *
 * 试看拦截的判定与文案来自 TrySeeRules 与 PlayerStateMapper，这里只负责显示；
 * 它的入场过渡见 [BlockedLayer]——常驻在树上跑 transition，不在状态切换的那一帧硬切。
 */
@Composable
internal fun PlayerOverlay(
    state: PlayerUiState,
    actions: PlayerActions,
    modifier: Modifier = Modifier,
    unlock: UnlockOptions = UnlockOptions(),
    onWatchAd: () -> Unit = {},
    hasRenderedFrame: Boolean = false,
) {
    val hasStarted = hasRenderedFrame || state.durationMs > 0L
    val bufferingVisual = rememberBufferingVisual(
        isBuffering = state.isBuffering,
        isPlaying = state.isPlaying,
        hasStarted = hasStarted,
    )
    when (state.phase) {
        is PlaybackPhase.Parsing, PlaybackPhase.Idle -> PlaybackVeil(label = MSG_LOADING, modifier = modifier)
        is PlaybackPhase.Failed -> FailedOverlay(state.errorMessage.orEmpty(), actions.onRetry, modifier)
        // 拦截层不在这里画：它要常驻到树上才跑得了入场动画（见 BlockedLayer）
        is PlaybackPhase.Blocked -> Unit
        is PlaybackPhase.Playing -> PlayingPhaseOverlay(
            errorMessage = state.errorMessage,
            bufferingVisual = bufferingVisual,
            onRetry = actions.onRetry,
            modifier = modifier,
        )
    }
    PlayerBlockedOverlay(
        visible = state.phase is PlaybackPhase.Blocked,
        ui = BlockedUi(
            notice = state.trySeeNotice.orEmpty(),
            unlock = unlock,
            onUpgrade = actions.onUpgrade,
            onBuy = actions.onBuy,
            onWatchAd = onWatchAd,
        ),
        modifier = modifier,
    )
}

@Composable
private fun PlayingPhaseOverlay(
    errorMessage: String?,
    bufferingVisual: BufferingVisual,
    onRetry: () -> Unit,
    modifier: Modifier = Modifier,
) {
    when {
        errorMessage != null -> FailedOverlay(errorMessage, onRetry, modifier)
        bufferingVisual == BufferingVisual.StartupVeil -> PlaybackVeil(label = MSG_BUFFERING, modifier = modifier)
        bufferingVisual == BufferingVisual.MidPlaybackPill -> RebufferingPill(modifier = modifier)
        else -> Unit
    }
}


@Composable
internal fun OverlayScaffold(modifier: Modifier, content: @Composable ColumnScope.() -> Unit) {
    Box(
        modifier = modifier.background(MaterialTheme.colorScheme.surface),
        contentAlignment = Alignment.Center,
    ) {
        Column(
            horizontalAlignment = Alignment.CenterHorizontally,
            modifier = Modifier.padding(horizontal = Spacing.xl),
            content = content,
        )
    }
}
/**
 * 卡死兜底：缓冲既没时长也没进度，说明这条线路没在出流。
 *
 * 版式与播放器其它弹层一致（`surfaceContainerHigh` + `AppShape.large`）：
 * 标题 + 一行说明 + 等宽两颗按钮，不放大图标、不用金色装饰。
 *  - 「重新连接」是主按钮；点下去立刻进入进行态（禁用 + 重新连接中…），2 秒后复位；
 *  - 「换线路」只在有多条线路时出现，样式与主按钮同形（只是底色不同）——
 *    源站挂掉时换线往往比等它重连有效，但只有一条线路时这个入口没有意义。
 */
@Composable
internal fun StalledHint(
    onRetry: () -> Unit,
    onSwitchLine: () -> Unit,
    canSwitchLine: Boolean,
    modifier: Modifier = Modifier,
) {
    var retrying by remember { mutableStateOf(false) }
    // 卡片不一定马上消失（重连也可能又卡住），给一个固定窗口把按钮复位，避免永远转圈
    LaunchedEffect(retrying) {
        if (!retrying) return@LaunchedEffect
        delay(STALLED_RETRY_FEEDBACK_MS)
        retrying = false
    }
    Surface(
        shape = AppShape.large,
        color = MaterialTheme.colorScheme.surfaceContainerHigh,
        modifier = modifier.widthIn(max = Spacing.xxl * 7),
    ) {
        Column(
            modifier = Modifier.padding(horizontal = Spacing.lg, vertical = Spacing.md),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Text(
                text = MSG_STALLED,
                style = MaterialTheme.typography.titleSmall,
                fontWeight = FontWeight.SemiBold,
                color = MaterialTheme.colorScheme.onSurface,
            )
            Spacer(Modifier.height(Spacing.xxs))
            Text(
                text = MSG_STALLED_HINT,
                style = MaterialTheme.typography.bodySmall,
                color = starveilExtraColors.textMuted,
                textAlign = TextAlign.Center,
            )
            Spacer(Modifier.height(Spacing.md))
            Row(horizontalArrangement = Arrangement.spacedBy(Spacing.sm)) {
                Button(
                    onClick = {
                        retrying = true
                        onRetry()
                    },
                    enabled = !retrying,
                    shape = AppShape.medium,
                    contentPadding = PaddingValues(horizontal = Spacing.md, vertical = Spacing.xs),
                ) {
                    if (retrying) {
                        CircularProgressIndicator(
                            modifier = Modifier.size(IconSize.sm),
                            strokeWidth = Spacing.xxs,
                            color = MaterialTheme.colorScheme.onPrimary,
                        )
                        Spacer(Modifier.width(Spacing.xs))
                    }
                    Text(text = if (retrying) MSG_RETRYING else MSG_RETRY)
                }
                if (canSwitchLine) {
                    // 与主按钮同形同高，只换底色：不是"链接"，是平级出口
                    Button(
                        onClick = onSwitchLine,
                        enabled = !retrying,
                        shape = AppShape.medium,
                        contentPadding = PaddingValues(horizontal = Spacing.md, vertical = Spacing.xs),
                        colors = ButtonDefaults.buttonColors(
                            containerColor = starveilExtraColors.chipBackground,
                            contentColor = MaterialTheme.colorScheme.onSurface,
                        ),
                    ) {
                        Text(text = MSG_SWITCH_LINE)
                    }
                }
            }
        }
    }
}

@Composable
private fun RebufferingPill(modifier: Modifier = Modifier) {
    Box(modifier = modifier, contentAlignment = Alignment.Center) {
        Surface(
            shape = AppShape.full,
            color = starveilExtraColors.imageGlass,
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(Spacing.xs),
                modifier = Modifier.padding(horizontal = Spacing.md, vertical = Spacing.sm),
            ) {
                CircularProgressIndicator(
                    modifier = Modifier.size(IconSize.sm),
                    strokeWidth = Spacing.xxs,
                    color = starveilExtraColors.onImage,
                )
                Text(
                    text = MSG_BUFFERING,
                    style = MaterialTheme.typography.labelMedium,
                    color = starveilExtraColors.onImage,
                )
            }
        }
    }
}

@Composable
private fun FailedOverlay(message: String, onRetry: () -> Unit, modifier: Modifier = Modifier) {
    OverlayScaffold(modifier) {
        Text(
            text = message.ifBlank { MSG_PARSE_FAILED },
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onBackground,
            textAlign = TextAlign.Center,
        )
        Spacer(Modifier.height(Spacing.lg))
        Button(onClick = onRetry, shape = AppShape.small, modifier = Modifier.widthIn(min = MinActionWidth)) {
            Text(MSG_RETRY)
        }
    }
}


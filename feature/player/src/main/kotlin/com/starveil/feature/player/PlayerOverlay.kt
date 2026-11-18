package com.starveil.feature.player

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInVertically
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.platform.LocalDensity
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.AppShape
import com.starveil.core.designsystem.token.IconSize
import com.starveil.core.designsystem.token.Motion
import com.starveil.core.designsystem.token.Spacing
import com.starveil.core.model.PlaybackPhase
import com.starveil.core.model.TrySeeCopy
import kotlin.math.roundToInt
import kotlinx.coroutines.delay
import com.adamglin.phosphoricons.regular.WarningCircle
import com.adamglin.phosphoricons.Regular
import com.adamglin.PhosphorIcons
import androidx.compose.runtime.setValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.material3.Surface
import androidx.compose.material3.Icon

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
) {
    when (state.phase) {
        is PlaybackPhase.Parsing, PlaybackPhase.Idle -> PlaybackVeil(label = MSG_LOADING, modifier = modifier)
        is PlaybackPhase.Failed -> FailedOverlay(state.errorMessage.orEmpty(), actions.onRetry, modifier)
        // 拦截层不在这里画：它要常驻到树上才跑得了入场动画（见 BlockedLayer）
        is PlaybackPhase.Blocked -> Unit
        is PlaybackPhase.Playing -> when {
            state.errorMessage != null -> FailedOverlay(state.errorMessage.orEmpty(), actions.onRetry, modifier)
            // 暂停时 Media3 仍可能停在 STATE_BUFFERING（缓冲区还没填满），那不是"等流"，
            // 是用户自己按了暂停：只在有意播放时才盖这层，否则暂停画面会被遮罩当成卡死。
            state.isBuffering && state.isPlaying -> PlaybackVeil(label = MSG_BUFFERING, modifier = modifier)
            else -> Unit
        }
    }
    BlockedLayer(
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

/**
 * 付费墙浮层：常驻在树上，靠 [AnimatedVisibility] 淡入 + 轻微上移入场。
 *
 * 以前这里就是 `when (phase) { is Blocked -> BlockedOverlay(...) }`：浮层在状态切换的那一帧
 * 直接以不透明的 `surface` 铺满画面，等于硬切——压在亮的视频画面上就是"闪一下"。
 * 常驻之后，`visible` 由 false 变 true 的那一帧走的是 transition 首帧（alpha = 0、
 * 整体下沉一个 [Spacing.sm]，200ms 内淡入并升到位），第一帧没有任何不透明色块落到画面上；
 * 解锁成功、phase 离开 Blocked 时同样淡出，不是啪一下消失。
 *
 * 只动 alpha 与一个固定的纵向位移：`scaleIn` / `expandIn` 那类尺寸动画的首帧尺寸是按
 * 0 算的，一帧量错就又变成新的"闪一下"。时长取 [Motion.MediumMs]（200ms）。
 */
@Composable
private fun BlockedLayer(visible: Boolean, ui: BlockedUi, modifier: Modifier = Modifier) {
    // 位移只借 Spacing 令牌换算成 px，不写裸 dp（detekt 的 NoBareDp 会拦）
    val risePx = with(LocalDensity.current) { Spacing.sm.toPx().roundToInt() }
    AnimatedVisibility(
        visible = visible,
        enter = fadeIn(tween(Motion.MediumMs, easing = Motion.standard)) +
            slideInVertically(tween(Motion.MediumMs, easing = Motion.standard)) { risePx },
        exit = fadeOut(tween(Motion.ShortMs, easing = Motion.standard)),
        modifier = modifier,
    ) {
        BlockedOverlay(ui = ui, modifier = Modifier.fillMaxSize())
    }
}

@Composable
private fun OverlayScaffold(modifier: Modifier, content: @Composable ColumnScope.() -> Unit) {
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

/** 试看拦截的参数包，避免 Composable 超过 5 个参数。 */
private data class BlockedUi(
    val notice: String,
    val unlock: UnlockOptions,
    val onUpgrade: () -> Unit,
    val onBuy: () -> Unit,
    val onWatchAd: () -> Unit,
)

/**
 * 试看拦截：标题 + 说明 + 出口按钮。
 *
 * 三个出口**并排成一行**、等分宽度、药丸形，顺序固定：会员、积分、广告。
 * 会员体系关闭时服务端 `can_vip=0`，这里不会渲染会员按钮；
 * 广告未接入时 `can_ad=0` 且网关 Noop，同样不渲染。
 */
@Composable
private fun BlockedOverlay(ui: BlockedUi, modifier: Modifier = Modifier) {
    OverlayScaffold(modifier) {
        Text(
            text = TrySeeCopy.TITLE,
            style = MaterialTheme.typography.headlineSmall.copy(fontWeight = FontWeight.Bold),
            color = MaterialTheme.colorScheme.onBackground,
            textAlign = TextAlign.Center,
        )
        Spacer(Modifier.height(Spacing.sm))
        Text(
            text = noticeOf(ui),
            style = MaterialTheme.typography.bodyMedium,
            color = starveilExtraColors.textMuted,
            textAlign = TextAlign.Center,
        )
        Spacer(Modifier.height(Spacing.md))
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(Spacing.xs),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            if (ui.unlock.canUpgrade) {
                UnlockButton(label = ACTION_UPGRADE, onClick = ui.onUpgrade, modifier = Modifier.weight(1f))
            }
            if (ui.unlock.canRedeemPoints) {
                UnlockButton(
                    label = pointsUnlockLabel(ui.unlock.pointsPrice),
                    onClick = ui.onBuy,
                    modifier = Modifier.weight(1f),
                )
            }
            if (ui.unlock.canWatchAd) {
                UnlockButton(label = ACTION_WATCH_AD, onClick = ui.onWatchAd, modifier = Modifier.weight(1f))
            }
        }
    }
}

/**
 * 药丸解锁按钮：所有出口同排等分宽度，文案强制单行。
 *
 * 三个出口并排时每个只剩三分之一宽度，字号收到 labelSmall 才有机会放下"199 积分兑换本集"；
 * 实在放不下就省略号截断，不折行——折行会让三个按钮高度不齐，整排看着歪。
 */
@Composable
private fun UnlockButton(label: String, onClick: () -> Unit, modifier: Modifier = Modifier) {
    Button(
        onClick = onClick,
        shape = AppShape.full,
        modifier = modifier,
        contentPadding = PaddingValues(horizontal = Spacing.xs, vertical = Spacing.sm),
    ) {
        Text(
            text = label,
            style = MaterialTheme.typography.labelSmall,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

/**
 * 说明文案：单一开关后会员 / 积分 / 广告共用一套，不再按"能走哪些出口"拼。
 * `ui.notice` 优先（状态层已经算好），空串时回落到统一文案。
 */
private fun noticeOf(ui: BlockedUi): String = ui.notice.ifBlank { TrySeeCopy.HINT }

private const val ACTION_UPGRADE = "开通会员"

private const val ACTION_WATCH_AD = "看广告解锁本集"

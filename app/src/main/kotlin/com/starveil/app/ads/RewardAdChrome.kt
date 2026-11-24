package com.starveil.app.ads

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import com.starveil.core.common.AppResult
import com.starveil.core.data.AdUnlockRepository
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.launch
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush

import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import com.adamglin.PhosphorIcons
import com.adamglin.phosphoricons.Fill
import com.adamglin.phosphoricons.fill.Gift
import com.adamglin.phosphoricons.Bold
import com.adamglin.phosphoricons.bold.X
import com.starveil.core.designsystem.component.AdBadge
import com.starveil.core.designsystem.component.StarveilDialog
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.AdSkin
import com.starveil.core.designsystem.token.AppShape
import com.starveil.core.designsystem.token.Spacing

/**
 * 激励广告浮层的统一外壳：**直投图片与直投视频共用一套观感**。
 *
 * 版式（对齐商业激励位的三层）：
 * - 左上「广告」角标（合规标识，不可省）
 * - 右上：观看中只有关闭按钮（点了先二次确认），看满后原地变成「领取奖励」
 * - 底部状态行 + 主按钮：秒数只在这里出现一次，不再和右上角重复
 *
 * 接入聚合 SDK 后，中间那屏播放器归平台渲染（角标/倒计时/跳过都由它决定），
 * 这套外壳只服务直投素材与「广告前/广告后」我们自己的界面。
 */

/**
 * 顶部条：左「广告」角标，右关闭 / 领取。
 *
 * 不画倒计时环：秒数在底部按钮上已经写清楚了，右上再来一个环是同一信息的第二份，
 * 用户在 5 秒里看到两个数字反而是噪音。
 */
@Composable
internal fun RewardAdTopBar(
    /** 看满后右上角从「关闭」变「领取奖励」，与底部按钮同效。 */
    finished: Boolean,
    onRequestClose: () -> Unit,
    onClaim: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Row(
        modifier = modifier
            .fillMaxWidth()
            .statusBarsPadding()
            .padding(horizontal = Spacing.lg, vertical = Spacing.md),
        verticalAlignment = Alignment.Top,
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        AdBadge()
        if (finished) {
            ClaimChip(onClick = onClaim)
        } else {
            CloseButton(onClick = onRequestClose)
        }
    }
}

/**
 * 看满后的领取入口：**广告皮肤**的橙金渐变胶囊。
 *
 * 不跟主题走（见 [AdSkin]）：这一颗是"广告内的动作"，用户应该一眼认出它属于广告，
 * 而不是应用自己的主色按钮。与底部主按钮同一个动作，视觉也是同一套。
 */
@Composable
private fun ClaimChip(onClick: () -> Unit) {
    Row(
        modifier = Modifier
            .clip(AppShape.full)
            .background(Brush.horizontalGradient(listOf(AdSkin.claimStart, AdSkin.claimEnd)))
            .clickable(onClick = onClick)
            .padding(horizontal = Spacing.md, vertical = Spacing.xs),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(Spacing.xxs),
    ) {
        Icon(
            imageVector = PhosphorIcons.Fill.Gift,
            contentDescription = null,
            tint = AdSkin.claimText,
            modifier = Modifier.size(Spacing.lg),
        )
        Text(
            text = CHIP_CLAIM_LABEL,
            style = MaterialTheme.typography.labelLarge.copy(fontWeight = FontWeight.Bold),
            color = AdSkin.claimText,
        )
    }
}

/** 观看中的关闭：圆形玻璃底 + 叉，点击先经过二次确认。 */
@Composable
private fun CloseButton(onClick: () -> Unit) {
    Box(
        modifier = Modifier
            .size(Spacing.xxl)
            .clip(AppShape.full)
            .background(starveilExtraColors.imageGlass)
            .clickable(onClick = onClick),
        contentAlignment = Alignment.Center,
    ) {
        Icon(
            imageVector = PhosphorIcons.Bold.X,
            contentDescription = "关闭广告",
            tint = starveilExtraColors.onImage,
            modifier = Modifier.size(Spacing.lg),
        )
    }
}

/**
 * 底部状态行 + 主按钮。
 *
 * 状态与按钮文案由调用方给：倒计时中（不可点）、失败（关闭）、看满（领取奖励）。
 * 主按钮在"看满"时用强调色，其余时候是禁用态，避免用户反复点一个没反应的按钮。
 */
/**
 * 底部条要显示的全部内容。
 *
 * 收成一个对象而不是逐个参数：Compose 函数同样受 detekt 的 5 参数上限约束，
 * 而这里的状态（文案 / 可否点 / 是否强调 / 错误行）本来就是一组。
 */
internal data class RewardAdBarSpec(
    val status: String,
    val actionLabel: String,
    val actionEnabled: Boolean,
    val emphasized: Boolean,
    val onAction: () -> Unit,
    val message: String? = null,
)

@Composable
internal fun RewardAdActionBar(spec: RewardAdBarSpec, modifier: Modifier = Modifier) {
    val message = spec.message
    Column(
        modifier = modifier
            .fillMaxWidth()
            .padding(horizontal = Spacing.lg, vertical = Spacing.lg),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Text(
            text = spec.status,
            style = MaterialTheme.typography.bodyMedium,
            color = starveilExtraColors.onImage,
            textAlign = TextAlign.Center,
        )
        if (message != null) {
            Text(
                text = message,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.error,
                textAlign = TextAlign.Center,
                modifier = Modifier.padding(top = Spacing.xs),
            )
        }
        Spacer(Modifier.height(Spacing.md))
        ClaimButton(spec = spec, modifier = Modifier.fillMaxWidth())
    }
}

/** 广告主行动按钮：看满时是橙金渐变 + 礼盒图标，没看满时是半透明白的加载态。 */
@Composable
private fun ClaimButton(spec: RewardAdBarSpec, modifier: Modifier = Modifier) {
    val active = spec.emphasized && spec.actionEnabled
    val fill = if (active) {
        Brush.horizontalGradient(listOf(AdSkin.claimStart, AdSkin.claimEnd))
    } else {
        // 同一个色系退到半透明：形状不变，只降饱和度，避免"按钮换了个身份"
        Brush.horizontalGradient(listOf(AdSkin.pendingFill, AdSkin.pendingFill))
    }
    Row(
        modifier = modifier
            .height(Spacing.control)
            .clip(AppShape.full)
            .background(fill)
            .clickable(enabled = spec.actionEnabled, onClick = spec.onAction),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.Center,
    ) {
        if (active) {
            Icon(
                imageVector = PhosphorIcons.Fill.Gift,
                contentDescription = null,
                tint = AdSkin.claimText,
                modifier = Modifier.size(Spacing.xl),
            )
            Spacer(Modifier.width(Spacing.xs))
        }
        Text(
            text = spec.actionLabel,
            style = MaterialTheme.typography.titleSmall,
            fontWeight = if (active) FontWeight.Bold else FontWeight.Medium,
            color = if (active) AdSkin.claimText else AdSkin.pendingText,
        )
    }
}

/**
 * 关闭二次确认。
 *
 * 商业激励位都要这一层：观看进度一旦放弃就作废，直接关掉等于让用户白看几秒。
 * 用项目统一的 [StarveilDialog]，文案只说"会发生什么"，不吓唬用户。
 */
@Composable
internal fun RewardGiveUpDialog(onDismiss: () -> Unit, onConfirm: () -> Unit) {
    StarveilDialog(onDismissRequest = onDismiss) {
        Text(
            text = GIVE_UP_TITLE,
            style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.Bold),
            color = MaterialTheme.colorScheme.onSurface,
            textAlign = TextAlign.Center,
            modifier = Modifier.fillMaxWidth(),
        )
        Spacer(Modifier.height(Spacing.sm))
        Text(
            text = GIVE_UP_BODY,
            style = MaterialTheme.typography.bodyMedium,
            color = starveilExtraColors.textMuted,
            textAlign = TextAlign.Center,
            modifier = Modifier.fillMaxWidth(),
        )
        Spacer(Modifier.height(Spacing.lg))
        Button(onClick = onDismiss, modifier = Modifier.fillMaxWidth()) {
            Text(GIVE_UP_KEEP)
        }
        TextButton(onClick = onConfirm, modifier = Modifier.fillMaxWidth()) {
            Text(GIVE_UP_CONFIRM)
        }
    }
}

/**
 * 结算动作的状态机：`submitting` 与失败文案都收在这里，图片版与视频版共用。
 *
 * 抽出来是为了让两个浮层 Composable 不再各自带一份"是否在结算 / 失败说什么"的分支；
 * 解锁放行只看服务端 `complete` 的返回值（[AdUnlockRepository] 的契约），
 * 这里不判"看够了没有"——那是调用方按播放位置决定的。
 */
internal class RewardClaimer(
    private val token: String,
    private val repository: AdUnlockRepository,
    private val scope: CoroutineScope,
    private val onFinished: () -> Unit,
) {
    var submitting by mutableStateOf(false)
        private set
    var message by mutableStateOf<String?>(null)
        private set

    /** 用**此刻真实位置**补报一笔再结单：节流上报常停在门槛之前，漏这笔会被打回。 */
    fun claim(positionSec: Int) {
        if (submitting) return
        submitting = true
        message = null
        scope.launch {
            repository.reportProgress(token, positionSec)
            val unlocked = (repository.complete(token) as? AppResult.Success)?.value == true
            submitting = false
            if (unlocked) onFinished() else message = CLAIM_FAILED
        }
    }
}

private const val CLAIM_FAILED = "解锁失败，请重试"

/** 右上角空间只够两个字，语义与底部一致（都是"领取"）。 */
private const val CHIP_CLAIM_LABEL = "领取"
private const val GIVE_UP_TITLE = "确定放弃本次观看？"
private const val GIVE_UP_BODY = "关闭后本次观看不计入，无法获得本次解锁。"
private const val GIVE_UP_KEEP = "继续观看"
private const val GIVE_UP_CONFIRM = "放弃并关闭"

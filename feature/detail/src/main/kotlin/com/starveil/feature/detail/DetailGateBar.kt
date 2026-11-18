package com.starveil.feature.detail

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import com.adamglin.PhosphorIcons
import com.adamglin.phosphoricons.Regular
import com.adamglin.phosphoricons.regular.CloudSlash
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.AppShape
import com.starveil.core.designsystem.token.IconSize
import com.starveil.core.designsystem.token.Spacing

/**
 * 付费墙判定降级提示条（`gate_degraded`）。
 *
 * 服务端算不出"这一集解锁了没有"时会把整片按未解锁下发，已付费用户看到的和
 * "真没买"一模一样——他们只会以为会员失效，然后去投诉。这条提示条的唯一职责是把
 * "这是我们的问题、正在重试"讲出来，并在自动重拉也失败后给一个手动重试的出口。
 *
 * 判定正常（[DetailGateState.Ok]）时整条不渲染：没坏却挂一条提示，等于告诉用户
 * "可能有问题"。它也不是错误态——页面其余内容照常可用，所以样式跟着试看提示条走，
 * 不用 `errorContainer`。
 */
@Composable
internal fun DetailGateBar(gate: DetailGateState, onRetry: () -> Unit) {
    if (gate == DetailGateState.Ok) return
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = Spacing.pageHorizontal, vertical = Spacing.sm)
            .clip(AppShape.small)
            .background(starveilExtraColors.chipBackground)
            .padding(Spacing.md),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(Spacing.md),
    ) {
        Icon(
            imageVector = PhosphorIcons.Regular.CloudSlash,
            contentDescription = null,
            tint = starveilExtraColors.brandGold,
            modifier = Modifier.size(IconSize.md),
        )
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = GATE_DEGRADED_HINT,
                style = MaterialTheme.typography.labelLarge,
                color = starveilExtraColors.brandGold,
            )
            // 自动重拉还在路上时不给按钮：结果马上就到，多一个可以连点的入口只会多打请求
            if (gate == DetailGateState.Failed) {
                TextButton(onClick = onRetry) { Text(GATE_RETRY_LABEL) }
            }
        }
    }
}

/** 「正在重试」不是修辞：用户知道系统在自愈，才不会自己乱点把请求打乱。 */
private const val GATE_DEGRADED_HINT = "播放信息获取失败，正在重试"

private const val GATE_RETRY_LABEL = "重试"

package com.starveil.feature.pay

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import coil3.compose.AsyncImagePainter
import coil3.compose.SubcomposeAsyncImage
import coil3.compose.SubcomposeAsyncImageContent
import com.adamglin.PhosphorIcons
import com.adamglin.phosphoricons.Fill
import com.adamglin.phosphoricons.fill.Wallet
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.AppShape
import com.starveil.core.designsystem.token.IconSize
import com.starveil.core.designsystem.token.Spacing
import com.starveil.core.model.PaymentMethod

/**
 * 支付方式：一行可横向滑动的渠道卡（图标 + 名称），选中主色描边。
 *
 * 之前只有"药丸 + 渠道名"，在正规支付页里像一行标签：渠道没有品牌图标、
 * 也看不出这是一组可选项。现在每个渠道是一张 12dp 圆角的小卡：
 * 左侧图标（后台图库里配的 URL，没配就用内置钱包图标兜底），右侧名称，
 * 选中时主色描边 + 淡主色底。
 *
 * 渠道码原样回传（[PaymentMethod.code]），本地不枚举渠道，后端加渠道不用发版。
 * 会员模式下没有在线渠道时引导到下方卡密。
 */
@Composable
internal fun PayPaymentSection(
    state: PayUiState,
    onSelect: (String) -> Unit,
) {
    PaySectionCard(title = SECTION_TITLE) {
        when {
            state.payments.isEmpty() -> Text(
                text = if (state.isEpisodeMode) EMPTY_EPISODE_HINT else EMPTY_ONLINE_HINT,
                style = MaterialTheme.typography.bodySmall,
                color = starveilExtraColors.textMuted,
            )

            else -> MethodRow(
                methods = state.payments,
                selectedCode = state.selectedPaymentCode,
                onSelect = onSelect,
            )
        }
    }
}

@Composable
private fun MethodRow(
    methods: List<PaymentMethod>,
    selectedCode: String?,
    onSelect: (String) -> Unit,
) {
    LazyRow(horizontalArrangement = Arrangement.spacedBy(Spacing.sm)) {
        items(items = methods, key = { method -> method.code }) { method ->
            MethodCard(
                method = method,
                selected = method.code == selectedCode,
                onClick = { onSelect(method.code) },
            )
        }
    }
}

/** 单个渠道卡：图标 + 名称，选中主色描边。 */
@Composable
private fun MethodCard(
    method: PaymentMethod,
    selected: Boolean,
    onClick: () -> Unit,
) {
    val accent = MaterialTheme.colorScheme.primary
    Row(
        modifier = Modifier
            .clip(AppShape.medium)
            .background(
                if (selected) {
                    MaterialTheme.colorScheme.primaryContainer
                } else {
                    starveilExtraColors.chipBackground
                },
            )
            .border(
                width = if (selected) Spacing.xxs else Spacing.hairline,
                color = if (selected) accent else starveilExtraColors.divider,
                shape = AppShape.medium,
            )
            .clickable(onClick = onClick)
            .padding(horizontal = Spacing.md, vertical = Spacing.sm),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(Spacing.sm),
    ) {
        MethodIcon(icon = method.icon, tinted = !selected)
        Text(
            text = method.name,
            style = MaterialTheme.typography.labelLarge,
            fontWeight = FontWeight.Medium,
            color = if (selected) accent else starveilExtraColors.textMuted,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

/**
 * 渠道图标：后台配了图就用图，没配退回内置钱包图标。
 *
 * 图片走 Coil（与首页同一套全局 ImageLoader）；加载失败/为空时画内置图标，
 * 避免出现一块空白方块。
 */
@Composable
private fun MethodIcon(icon: String, tinted: Boolean) {
    val size = Modifier.size(IconSize.md)
    val shape = AppShape.medium
    if (icon.isBlank()) {
        BuiltinWallet(size = size, tinted = tinted)
        return
    }
    SubcomposeAsyncImage(
        model = icon,
        contentDescription = null,
        contentScale = ContentScale.Crop,
        modifier = size.clip(shape),
    ) {
        val imageState by painter.state.collectAsState()
        if (imageState is AsyncImagePainter.State.Success) {
            SubcomposeAsyncImageContent()
        } else {
            BuiltinWallet(size = size, tinted = tinted)
        }
    }
}

@Composable
private fun BuiltinWallet(size: Modifier, tinted: Boolean) {
    Box(
        modifier = size
            .clip(AppShape.medium)
            .background(starveilExtraColors.chipBackground),
        contentAlignment = Alignment.Center,
    ) {
        androidx.compose.material3.Icon(
            imageVector = PhosphorIcons.Fill.Wallet,
            contentDescription = null,
            tint = if (tinted) starveilExtraColors.textMuted else MaterialTheme.colorScheme.primary,
            modifier = Modifier.fillMaxSize(0.62f),
        )
    }
}

private const val SECTION_TITLE = "支付方式"
private const val EMPTY_ONLINE_HINT = "暂无可用的在线支付方式，可使用下方卡密开通会员"
private const val EMPTY_EPISODE_HINT = "暂无可用的支付方式，请稍后再试"

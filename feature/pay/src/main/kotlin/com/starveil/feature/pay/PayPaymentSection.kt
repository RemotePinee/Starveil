package com.starveil.feature.pay

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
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
 * 支付方式：一行图标 + 名称，直接排在页面上——**不套卡片，也不做卡片式选项**。
 *
 * 区块本身不套卡片（它只是一行渠道），但每个渠道要有底色：
 * 没有底色的图标 + 文字在深色页面上会散成几块，看不出"这是一组可选项"。
 * 未选中是 chip 底、选中换成主色容器色 + 1dp 主色描边，图标与文字同步变色。
 *
 * 渠道码原样回传（[PaymentMethod.code]），本地不枚举渠道，后端加渠道不用发版。
 * 会员模式下没有在线渠道时引导到下方卡密。
 */
@Composable
internal fun PayPaymentSection(
    state: PayUiState,
    onSelect: (String) -> Unit,
) {
    Column(verticalArrangement = Arrangement.spacedBy(Spacing.sm)) {
        PaySectionTitle(text = SECTION_TITLE)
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
            MethodItem(
                method = method,
                selected = method.code == selectedCode,
                onClick = { onSelect(method.code) },
            )
        }
    }
}

/** 单个渠道项：图标 + 名称，没有卡片底与描边，选中只靠颜色与字重。 */
@Composable
private fun MethodItem(
    method: PaymentMethod,
    selected: Boolean,
    onClick: () -> Unit,
) {
    val tint = if (selected) MaterialTheme.colorScheme.primary else starveilExtraColors.textMuted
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
                width = Spacing.hairline,
                color = if (selected) MaterialTheme.colorScheme.primary else starveilExtraColors.divider,
                shape = AppShape.medium,
            )
            .clickable(onClick = onClick)
            .padding(horizontal = Spacing.md, vertical = Spacing.sm),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(Spacing.sm),
    ) {
        MethodIcon(icon = method.icon, tint = tint)
        Text(
            text = method.name,
            style = MaterialTheme.typography.labelLarge,
            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
            color = tint,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

/**
 * 渠道图标：后台配了图就用图，没配退回内置钱包图标。
 *
 * 图片走 Coil（与首页同一套全局 ImageLoader）；加载失败/为空时画内置图标，
 * 避免出现一块空白。
 */
@Composable
private fun MethodIcon(icon: String, tint: Color) {
    if (icon.isBlank()) {
        BuiltinGlyph(tint = tint)
        return
    }
    SubcomposeAsyncImage(
        model = icon,
        contentDescription = null,
        contentScale = ContentScale.Crop,
        modifier = Modifier
            .size(IconSize.md)
            .clip(AppShape.small),
    ) {
        val imageState by painter.state.collectAsState()
        if (imageState is AsyncImagePainter.State.Success) {
            SubcomposeAsyncImageContent()
        } else {
            BuiltinGlyph(tint = tint)
        }
    }
}

/** 内置兜底图标：不再套一层圆角方块，就是一枚举着色的钱包。 */
@Composable
private fun BuiltinGlyph(tint: Color) {
    Icon(
        imageVector = PhosphorIcons.Fill.Wallet,
        contentDescription = null,
        tint = tint,
        modifier = Modifier.size(IconSize.md),
    )
}

private const val SECTION_TITLE = "支付方式"
private const val EMPTY_ONLINE_HINT = "暂无可用的在线支付方式，可使用下方卡密开通会员"
private const val EMPTY_EPISODE_HINT = "暂无可用的支付方式，请稍后再试"

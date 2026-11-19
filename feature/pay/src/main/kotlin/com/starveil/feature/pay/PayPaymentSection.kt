package com.starveil.feature.pay

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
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
import com.starveil.core.designsystem.component.horizontalEdgeFade
import com.starveil.core.designsystem.component.rememberEdgeFade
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
            state.payments.isNotEmpty() -> MethodRow(
                methods = state.payments,
                selectedCode = state.selectedPaymentCode,
                onSelect = onSelect,
            )

            // 渠道还没回来：先占住渠道行的高度，不能先说"暂无"——
            // 那句话只在接口确实没配渠道时才成立，先说出来再换掉比留白更晃。
            !state.auxLoaded -> MethodPlaceholder()

            else -> Text(
                text = if (state.isEpisodeMode) EMPTY_EPISODE_HINT else EMPTY_ONLINE_HINT,
                style = MaterialTheme.typography.bodySmall,
                color = starveilExtraColors.textMuted,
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
    val listState = rememberLazyListState()
    val fade = rememberEdgeFade(listState)
    // 渐隐直接挂在 LazyRow 上：渠道项没有 contentPadding，也没有外面那层卡片，
    // 再包一层 Box 只是多一个布局节点，擦掉的仍是同一圈像素。
    // 滚到端头时这一端的 chip 淡出，正好是「后面还有渠道」的暗示；
    // 渠道少到不用滚时 fade 两端都是 0，一行里不会留下任何痕迹。
    LazyRow(
        state = listState,
        modifier = Modifier.horizontalEdgeFade(fade, Spacing.lg, starveilExtraColors.fadeMask),
        horizontalArrangement = Arrangement.spacedBy(Spacing.sm),
    ) {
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
 * 两种"没有图"要分开看：
 * - [icon] 为空：后台真的没配图，内置钱包就是**最终形态**，直接画、不做淡入；
 * - 图还在路上或加载失败：那只是**占位**，先铺一块中性底色，图到了淡入。
 *   这里不能画钱包——用户会以为这个渠道就是钱包，点下去却跳到支付宝。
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
        // 图到了直接换：全局 ImageLoader 已经开了 crossfade（见 StarveilApplication），
        // 图片本身是渐出来的，这里再套一层 Crossfade 只会把淡入拖成两段。
        // 占位与图片同尺寸、同圆角，换的只是内容，渠道行的高度和宽度都不动。
        if (imageState is AsyncImagePainter.State.Success) {
            SubcomposeAsyncImageContent()
        } else {
            IconPlaceholder()
        }
    }
}

/** 图标占位：中性底色方块，尺寸与圆角都跟真实图标一致，所以图到了不用改布局。 */
@Composable
private fun IconPlaceholder() {
    Box(
        modifier = Modifier
            .size(IconSize.md)
            .clip(AppShape.small)
            .background(starveilExtraColors.chipBackground),
    )
}

/**
 * 渠道行占位：一块与 chip 同底色的圆角方块，撑住与真实渠道项一样高的那一行。
 *
 * 行高照 [MethodItem] 量：图标 [IconSize.md] 加上下各 [Spacing.sm] 的 chip 内边距。
 * 数据回来时渠道行落进同一高度，下面的卡密与提示不会被顶一下。
 */
@Composable
private fun MethodPlaceholder() {
    Row(modifier = Modifier.height(IconSize.md + Spacing.sm * 2)) {
        Box(
            modifier = Modifier
                .size(Spacing.xxl)
                .clip(AppShape.small)
                .background(starveilExtraColors.chipBackground),
        )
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

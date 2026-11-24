package com.starveil.feature.pay

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import com.adamglin.PhosphorIcons
import com.adamglin.phosphoricons.Fill
import com.adamglin.phosphoricons.fill.Coins
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.IconSize
import com.starveil.core.designsystem.token.Spacing

/**
 * 单集模式的信息块：讲清"换的是哪部剧的哪一集"。
 *
 * 只回显片名与集数，不展示套餐、不展示卡密——买断扣的是积分，没有支付方式可选。
 * 片名缺失时只说集数：**绝不把影片 id 摆给用户**，那是内部字段。
 */
@Composable
internal fun PayEpisodeBlock(state: PayUiState) {
    PaySectionCard(title = SECTION_TITLE) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Icon(
                imageVector = PhosphorIcons.Fill.Coins,
                contentDescription = null,
                tint = MaterialTheme.colorScheme.primary,
                modifier = Modifier.size(IconSize.item),
            )
            Spacer(Modifier.width(Spacing.sm))
            Column(verticalArrangement = Arrangement.spacedBy(Spacing.xxs)) {
                Text(
                    text = titleOf(state.args),
                    style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.Bold),
                    color = MaterialTheme.colorScheme.onSurface,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                // 第二行始终存在，内容取来源站条目名（正片 / 英语版 / 第 N 集）
                Text(
                    text = subtitleOf(state.args),
                    style = MaterialTheme.typography.bodySmall,
                    color = starveilExtraColors.textMuted,
                )
            }
        }
        Spacer(Modifier.height(Spacing.sm))
        Text(
            text = CAPTION,
            style = MaterialTheme.typography.bodySmall,
            color = starveilExtraColors.textMuted,
        )
    }
}
/** 标题优先用片名；拿不到片名时只说"本片内容"，不暴露 id。 */
private fun titleOf(args: PayArgs): String =
    args.vodName.ifBlank { "本片内容" }

/**
 * 第二行：**直接用来源站的条目名**（「正片」「英语版」「第 5 集」…）。
 *
 * 不写死"正片"：电影也分国语/英语/粤语版本，写死就把版本信息丢了。
 * 条目名缺失时才按集号兜底；这一行必须常驻——少了它标题下方会空一段，卡片像没排好。
 */
private fun subtitleOf(args: PayArgs): String = args.episodeTitle.ifBlank {
    if (args.episodeNumber > 1) "第 ${args.episodeNumber} 集" else FALLBACK_SUBTITLE
}

private const val FALLBACK_SUBTITLE = "正片"

/** 面向用户说清"花什么、得到什么"，不提后台配置。 */
private const val CAPTION = "消耗积分兑换后即可观看本集，积分不足会提示"
private const val SECTION_TITLE = "积分兑换"

package com.starveil.feature.pay

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.AppShape
import com.starveil.core.designsystem.token.Spacing

/**
 * 卡密兑换：独立卡片，卡号 + 卡密两个输入框，下面一颗兑换按钮。
 *
 * 后台生成的是「12 位卡号 + 8 位密码」，服务端按 `card_no` 定位、再用 `card_pwd`
 * 做恒定时间比较（`internal/repo/mysql/commerce.go` 的 `lockCard`）。只收一个输入框
 * 会把密码当卡号查，接口必然 400——这不是提示文案问题，是字段对不上。
 *
 * 到账提示不在这里算：会员卡给天数、金币卡给金币数由 `PayViewModel.redeemCard`
 * 按 `CardRedeem.cardType` 一次性事件发出，页面只负责渲染。
 */
@Composable
internal fun PayCardRedeem(
    state: PayUiState,
    onCardNoChange: (String) -> Unit,
    onCardPwdChange: (String) -> Unit,
    onRedeem: () -> Unit,
    /** 本页是否只有卡密这一个动作（没有在线套餐）：标题与说明换成"开通"口径。 */
    primary: Boolean = false,
) {
    PaySectionCard(
        title = if (primary) PRIMARY_TITLE else SECTION_TITLE,
        hint = HINT,
    ) {
        Column(verticalArrangement = Arrangement.spacedBy(Spacing.sm)) {
            CardCodeField(
                spec = CardFieldSpec(
                    value = state.cardNo,
                    placeholder = PLACEHOLDER_NO,
                    imeAction = ImeAction.Next,
                    onValueChange = onCardNoChange,
                ),
                enabled = !state.isSubmitting,
            )
            CardCodeField(
                spec = CardFieldSpec(
                    value = state.cardPwd,
                    placeholder = PLACEHOLDER_PWD,
                    imeAction = ImeAction.Done,
                    onValueChange = onCardPwdChange,
                ),
                enabled = !state.isSubmitting,
            )
            Button(
                onClick = onRedeem,
                enabled = state.canRedeem,
                shape = AppShape.medium,
                modifier = Modifier
                    .fillMaxWidth()
                    .height(FIELD_HEIGHT),
                contentPadding = PaddingValues(horizontal = Spacing.lg),
            ) {
                Text(
                    text = ACTION,
                    style = MaterialTheme.typography.labelMedium,
                    fontWeight = FontWeight.SemiBold,
                )
            }
        }
        Text(
            text = CAPTION,
            style = MaterialTheme.typography.labelSmall,
            color = starveilExtraColors.textFaint,
            modifier = Modifier.padding(top = Spacing.xxs),
        )
    }
}

/** 一个输入框的不可变描述；两个框只差占位、键盘动作与回调，样式共用一处。 */
private data class CardFieldSpec(
    val value: String,
    val placeholder: String,
    val imeAction: ImeAction,
    val onValueChange: (String) -> Unit,
)

/**
 * 卡密输入框：40dp 胶囊，与兑换键同高同圆角（AppShape.medium）。
 *
 * 不用 `OutlinedTextField`：它自带 56dp 最小高度和一圈描边，放进卡片里又高又重，
 * 和下面的按钮也拼不齐。这里自绘底色 + 无边框，视觉上是一行东西。
 */
@Composable
private fun CardCodeField(
    spec: CardFieldSpec,
    enabled: Boolean,
    modifier: Modifier = Modifier,
) {
    Box(
        modifier = modifier
            .fillMaxWidth()
            .height(FIELD_HEIGHT)
            .clip(AppShape.medium)
            .background(starveilExtraColors.chipBackground)
            .padding(horizontal = Spacing.md),
        contentAlignment = Alignment.CenterStart,
    ) {
        BasicTextField(
            value = spec.value,
            onValueChange = spec.onValueChange,
            enabled = enabled,
            singleLine = true,
            textStyle = MaterialTheme.typography.bodyMedium.copy(color = MaterialTheme.colorScheme.onSurface),
            cursorBrush = SolidColor(MaterialTheme.colorScheme.primary),
            // 卡号与密码都是数字：数字键盘比全键盘少一次切换，且不会误触字母。
            keyboardOptions = KeyboardOptions(
                keyboardType = KeyboardType.Number,
                imeAction = spec.imeAction,
            ),
            modifier = Modifier.fillMaxWidth(),
            decorationBox = { inner ->
                Box(contentAlignment = Alignment.CenterStart) {
                    if (spec.value.isEmpty()) {
                        Text(
                            text = spec.placeholder,
                            style = MaterialTheme.typography.bodySmall,
                            color = starveilExtraColors.textFaint,
                        )
                    }
                    inner()
                }
            },
        )
    }
}

private const val SECTION_TITLE = "卡密兑换"
/** 没有在线套餐时这张卡是本页唯一动作，标题用"开通"而不是"兑换"。 */
private const val PRIMARY_TITLE = "使用卡密开通"
private const val HINT = "会员卡 / 金币卡"
private const val PLACEHOLDER_NO = "请输入卡号"
private const val PLACEHOLDER_PWD = "请输入卡密"
private const val CAPTION = "兑换成功后按卡密类型到账：会员卡延长期限，金币卡充入金币"
private const val ACTION = "兑换"
private val FIELD_HEIGHT = Spacing.xxl + Spacing.sm

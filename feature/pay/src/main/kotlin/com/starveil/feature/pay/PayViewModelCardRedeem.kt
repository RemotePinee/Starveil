package com.starveil.feature.pay

import androidx.lifecycle.viewModelScope
import com.starveil.core.common.AppResult
import com.starveil.core.common.getOrNull
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/**
 * 卡密兑换的 ViewModel 逻辑：本地拦空值/超长 → 提交 → 成功后按卡类型提示并刷一次资料。
 *
 * 为什么放在 [PayViewModel] 之外：那个类已经顶到 detekt 的类体积上限，而卡密这条链
 * 自成一体——只用到状态、事件通道与 `purchaseFlow`，与会员/单集两条下单流程没有交叉。
 * 行为与原实现一字不差（UI 在 `PayCardRedeem.kt`，本文件只放状态部分）。
 */
internal fun PayViewModel.redeemCard() {
    val current = cardState.value
    val code = current.cardCode.trim().uppercase()
    when {
        current.isSubmitting -> Unit
        code.isEmpty() -> notifyMessage("请输入卡密")
        code.length > MAX_CARD_LENGTH -> notifyMessage("卡密格式不正确，请核对后重试")
        else -> submitCard(code)
    }
}

/** 提交流程：成功按卡类型提示并刷资料；失败走统一的错误映射。 */
private fun PayViewModel.submitCard(code: String) {
    cardState.update { it.copy(isSubmitting = true) }
    viewModelScope.launch {
        when (val result = purchaseFlow.redeemCard(code)) {
            is AppResult.Success -> {
                cardState.update { it.copy(isSubmitting = false, cardCode = "") }
                notifyMessage(result.value.redeemMessage())
                refreshProfile()
            }

            is AppResult.Failure -> failSubmissionForUi(result.error)
        }
    }
}

/** 只刷资料：卡密兑换成功后调用，让会员到期 / 金币是最新值。 */
internal suspend fun PayViewModel.refreshProfile() {
    val repository = userRepository ?: return
    val profile = repository.loadProfile().getOrNull() ?: return
    cardState.update { it.copy(profile = profile) }
}

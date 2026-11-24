package com.starveil.feature.pay

import android.widget.Toast
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.adamglin.PhosphorIcons
import com.adamglin.phosphoricons.Regular
import com.adamglin.phosphoricons.regular.ArrowLeft
import com.adamglin.phosphoricons.regular.ClockCounterClockwise
import com.starveil.core.designsystem.mirrorIconInRtl
import com.starveil.core.designsystem.component.StarveilLoadingScreen
import com.starveil.core.designsystem.LocalDockInset
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.AppShape
import com.starveil.core.designsystem.token.IconSize
import com.starveil.core.designsystem.token.Spacing
import com.starveil.core.model.PayPlan
import com.starveil.core.model.PayTips

/**
 * 支付页（会员套餐 / 在线充值 / 卡密 / 单集购买）。
 *
 * 只渲染状态、上抛事件：下单、卡密、买集都在 [PayViewModel]。
 * **不在本模块打开浏览器**——H5 支付地址通过 [onOpenPayment] 交给 `:app`，
 * 直接 `startActivityForResult(BrowserActivity)`。
 *
 * 页面结构分两块，互不共用：
 * - 会员模式：[PayMembershipHero] → 待支付订单 → [PayPlanSection] → [PayPaymentSection]
 * → [PayCardRedeem] → 充值提示；
 * - 单集模式：[PayEpisodeBlock] → [PayPaymentSection]，不展示套餐与卡密。
 *
 * 底部提交按钮固定在滚动区之外（[PayBottomBar]），价格只出现在按钮文案里，不重复。
 */
@Composable
fun PayScreen(
    viewModel: PayViewModel,
    onBack: () -> Unit,
    onOpenPayment: (String) -> Unit,
    modifier: Modifier = Modifier,
) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    val context = LocalContext.current
    LaunchedEffect(viewModel) {
        viewModel.events.collect { event ->
            when (event) {
                is PayEvent.OpenPayment -> onOpenPayment(event.url)
                is PayEvent.Message -> Toast.makeText(context, event.text, Toast.LENGTH_SHORT).show()
            }
        }
    }
    PayContent(
        state = state,
        actions = PayActions(
            onBack = onBack,
            onSelectPlan = viewModel::onPlanSelected,
            onSelectPayment = viewModel::onPaymentSelected,
            onCardCodeChange = viewModel::onCardCodeChange,
            onRedeemCard = viewModel::redeemCard,
            onPay = viewModel::submit,
            onRetry = viewModel::retry,
            onOpenExternal = onOpenPayment,
        ),
        modifier = modifier,
    )
}

/** 页面回调集合，避免 [PayContent] 参数越堆越多（detekt 参数上限 5）。 */
private data class PayActions(
    val onBack: () -> Unit,
    val onSelectPlan: (Int) -> Unit,
    val onSelectPayment: (String) -> Unit,
    val onCardCodeChange: (String) -> Unit,
    val onRedeemCard: () -> Unit,
    val onPay: () -> Unit,
    val onRetry: () -> Unit,
    val onOpenExternal: (String) -> Unit,
)

@Composable
private fun PayContent(state: PayUiState, actions: PayActions, modifier: Modifier = Modifier) {
    // 状态栏避让放在页面内容层：背景铺满整屏，内容整体下移一个状态栏高度。
    Column(
        modifier = modifier
            .fillMaxSize()
            .background(MaterialTheme.colorScheme.background)
            .statusBarsPadding(),
    ) {
        Column(
            modifier = Modifier
                .fillMaxSize()
                // dock 浮在内容之上：整页避开它的高度，底部提交栏才不会被盖住。
                .padding(bottom = LocalDockInset.current),
        ) {
            PayTopBar(isEpisodeMode = state.isEpisodeMode, onBack = actions.onBack)
            when {
                state.isLoading -> StarveilLoadingScreen()
                state.errorMessage != null -> PayError(
                    message = state.errorMessage.orEmpty(),
                    onRetry = actions.onRetry,
                )
                else -> PayBody(state = state, actions = actions)
            }
        }
    }
}

@Composable
private fun PayTopBar(isEpisodeMode: Boolean, onBack: () -> Unit) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = Spacing.sm, vertical = Spacing.xs),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(Spacing.xxs),
    ) {
        IconButton(onClick = onBack) {
            Icon(
                imageVector = PhosphorIcons.Regular.ArrowLeft,
                contentDescription = "返回",
                tint = MaterialTheme.colorScheme.onSurface,
                modifier = Modifier.size(IconSize.md).mirrorIconInRtl(),
            )
        }
        Text(
            text = if (isEpisodeMode) TITLE_EPISODE else TITLE_MEMBERSHIP,
            style = MaterialTheme.typography.titleMedium,
            color = MaterialTheme.colorScheme.onSurface,
        )
    }
}

@Composable
private fun PayBody(state: PayUiState, actions: PayActions) {
    Column(modifier = Modifier.fillMaxSize()) {
        Column(
            modifier = Modifier
                .weight(WEIGHT_FULL)
                .verticalScroll(rememberScrollState())
                .padding(horizontal = Spacing.pageHorizontal, vertical = Spacing.md),
            verticalArrangement = Arrangement.spacedBy(Spacing.lg),
        ) {
            if (state.isEpisodeMode) {
                EpisodeBody(state = state, onPay = actions.onPay)
            } else {
                MembershipBody(state = state, actions = actions)
            }
        }
        // 单集模式的操作按钮画在内容里（见 EpisodeBody）：一次只换一集，
        // 把唯一的动作钉在屏幕最下沿，等于让用户跨半个空屏去够它。
        // 会员页没有套餐可买时不摆提交栏：按钮永远是灰的，只会让人以为坏了
        if (!state.isEpisodeMode && state.plans.isNotEmpty()) {
            PayBottomBar(state = state, onPay = actions.onPay)
        }
    }
}

/**
 * 会员模式。
 *
 * 有套餐：Hero → 订单提示 → 套餐 → 支付方式 → 卡密 → 充值提示。
 *
 * **没有套餐**：套餐与支付方式两块一起隐藏（选不出套餐时支付方式没有意义），
 * 但不能把整页留空——会员页还有状态、权益与卡密。这时改成
 * Hero → 说明 → 卡密（本页唯一动作）→ 充值提示，卡密卡成为页面的主块。
 */
@Composable
private fun MembershipBody(state: PayUiState, actions: PayActions) {
    val hasPlans = state.plans.isNotEmpty()
    PayMembershipHero(state = state)
    if (hasPlans) {
        PayOrderNotice(state = state)
        PayPlanSection(state = state, onSelect = actions.onSelectPlan)
        state.renewalHint?.let { RenewalHint(text = it) }
        PayPaymentSection(state = state, onSelect = actions.onSelectPayment)
    } else {
        PayOnlineClosedNotice()
    }
    PayCardRedeem(
        state = state,
        onCodeChange = actions.onCardCodeChange,
        onRedeem = actions.onRedeemCard,
        primary = !hasPlans,
    )
    TipsBlock(tips = state.tips, auxLoaded = state.auxLoaded, onOpenExternal = actions.onOpenExternal)
}

/** 续费提示：一行小字说明"这次续费后到期日是哪天"，顺延而不是覆盖剩余天数。 */
@Composable
private fun RenewalHint(text: String) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = Spacing.xxs),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(Spacing.xs),
    ) {
        Icon(
            imageVector = PhosphorIcons.Regular.ClockCounterClockwise,
            contentDescription = null,
            tint = starveilExtraColors.brandGold,
            modifier = Modifier.size(IconSize.sm),
        )
        Text(
            text = text,
            style = MaterialTheme.typography.labelMedium,
            color = starveilExtraColors.textMuted,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

/**
 * 在线购买未开放时的说明条。
 *
 * 不用整块空卡，也不弹错误：这是运营没配价，不是用户操作失败。
 * 一句话说清"现在只能用什么"，比留一块空白专业。
 */
@Composable
private fun PayOnlineClosedNotice() {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clip(AppShape.medium)
            .background(starveilExtraColors.chipBackground)
            .padding(horizontal = Spacing.md, vertical = Spacing.sm),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(Spacing.sm),
    ) {
        Text(
            text = "在线购买暂未开放，可用下方卡密直接开通会员。",
            style = MaterialTheme.typography.bodySmall,
            color = starveilExtraColors.textMuted,
        )
    }
}

/**
 * 单集模式：只回显影片/集数与积分规则。
 *
 * **不出现支付方式**：买断单集扣的是积分（服务端 `Payment::buyEpisode`），
 * 跟支付宝/微信没关系，摆一条渠道选择只会让人以为要付钱。
 */
@Composable
private fun EpisodeBody(state: PayUiState, onPay: () -> Unit) {
    PayEpisodeBlock(state = state)
    // 动作紧跟信息块：兑换页只有一个动作，放在内容里，别钉在屏幕最下沿
    PayEpisodeSubmit(state = state, onPay = onPay)
}

/**
 * 单集模式的提交按钮：整行宽、紧跟信息块。
 *
 * 与会员页的底部动作条分开画：那一页要常驻"合计 + 支付"，这一页只有一个动作，
 * 悬在屏底反而离内容很远，用户要跨半个空屏去够。
 */
@Composable
private fun PayEpisodeSubmit(state: PayUiState, onPay: () -> Unit) {
    Button(
        onClick = onPay,
        enabled = state.canSubmit,
        modifier = Modifier
            .fillMaxWidth()
            .height(Spacing.control),
        shape = AppShape.medium,
        colors = ButtonDefaults.buttonColors(
            containerColor = MaterialTheme.colorScheme.primary,
            contentColor = MaterialTheme.colorScheme.onPrimary,
            disabledContainerColor = starveilExtraColors.chipBackground,
            disabledContentColor = starveilExtraColors.textFaint,
        ),
    ) {
        if (state.isSubmitting) {
            CircularProgressIndicator(
                modifier = Modifier.size(IconSize.sm),
                color = MaterialTheme.colorScheme.onPrimary,
                strokeWidth = Spacing.xxs,
            )
        } else {
            Text(text = state.submitLabel, style = MaterialTheme.typography.labelLarge)
        }
    }
}

/**
 * 充值提示 + 在线充值入口。
 *
 * 一行：左边提示文案（单行省略），右边「在线充值」。整条给 chip 底和圆角，
 * 不再上下堆两行——原来文案一行、按钮一行，在支付页底部像两块散落的说明。
 * 两个都为空时整块不渲染。
 *
 * @param auxLoaded 提示是否已经跑过一轮（见 [PayUiState.auxLoaded]）。没有内容又还没跑完时
 *   渲染等高占位：提示卡得像第一帧就在那里，不能等接口回来再整块插进来把上面内容顶上去。
 */
@Composable
private fun TipsBlock(tips: PayTips?, auxLoaded: Boolean, onOpenExternal: (String) -> Unit) {
    if (tips == null) {
        if (!auxLoaded) TipsPlaceholder()
        return
    }
    val hasHint = tips.payHint.isNotBlank()
    if (!hasHint && !tips.hasExternalRecharge) return
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clip(AppShape.medium)
            .background(starveilExtraColors.chipBackground)
            .padding(start = Spacing.md, end = Spacing.xs, top = Spacing.xs, bottom = Spacing.xs),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            text = tips.payHint,
            style = MaterialTheme.typography.bodySmall,
            color = starveilExtraColors.textMuted,
            modifier = Modifier.weight(1f),
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
        if (tips.hasExternalRecharge) {
            TextButton(
                onClick = { onOpenExternal(tips.payUrl) },
                contentPadding = PaddingValues(horizontal = Spacing.sm, vertical = Spacing.none),
                modifier = Modifier.height(Spacing.xxl),
            ) {
                Text(
                    text = EXTERNAL_RECHARGE,
                    style = MaterialTheme.typography.labelMedium,
                    color = MaterialTheme.colorScheme.primary,
                    maxLines = 1,
                )
            }
        }
    }
}

/**
 * 提示卡占位：高度对齐成品里最厚的那种——一行文案 + 一个 [Spacing.xxl] 高的「在线充值」按钮。
 *
 * 只有一句文案时成品会矮一档，但占位帧还不知道是哪种，按高的那种占：内容回来最多缩一点，
 * 比整块从无到有插进来稳。不放任何文字——占位不该被读成一条提示。
 */
@Composable
private fun TipsPlaceholder() {
    Box(
        modifier = Modifier
            .fillMaxWidth()
            .height(Spacing.xxl + Spacing.xs * 2)
            .clip(AppShape.medium)
            .background(starveilExtraColors.chipBackground),
    )
}

@Composable
private fun PayError(message: String, onRetry: () -> Unit) {
    Column(
        modifier = Modifier
            .fillMaxSize()
            .padding(Spacing.pageHorizontal),
        verticalArrangement = Arrangement.Center,
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Text(
            text = message,
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        Button(onClick = onRetry, modifier = Modifier.padding(top = Spacing.md)) { Text("重试") }
    }
}


private const val TITLE_MEMBERSHIP = "会员中心"
private const val TITLE_EPISODE = "积分兑换"
private const val EXTERNAL_RECHARGE = "在线充值"
private const val WEIGHT_FULL = 1f


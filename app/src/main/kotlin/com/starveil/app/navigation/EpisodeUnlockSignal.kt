package com.starveil.app.navigation

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LifecycleEventEffect
import androidx.navigation.NavHostController
import com.starveil.feature.pay.PayViewModel
import com.starveil.feature.pay.RESULT_EPISODE_UNLOCKED
import kotlinx.coroutines.launch

/**
 * 单集买断结果在支付页与播放页之间怎么传。
 *
 * 用上一页的 `savedStateHandle`，不用事件总线/全局单例：
 * - 结果只对"那一页这一次返回"有意义，挂在 [androidx.navigation.NavBackStackEntry] 上
 *   天然就是一次性的，页面销毁它跟着销毁；
 * - 转屏与进程回收都由 Navigation 一起还原，不用自己写持久化；
 * - 事件总线要额外管生命周期、重复消费、订阅者是否还活着（AGENTS.md 第 6 节禁全局可变单例）。
 */

/**
 * 支付页写回的一次性信号。
 *
 * @property unlocked true 表示"本集刚解锁"，播放页要重查一次闸门
 * @property consume 播放页处理完后调用，把信号清掉
 */
class EpisodeUnlockSignal(val unlocked: Boolean, val consume: () -> Unit) {

    companion object {
        /** 没有信号（详情页内嵌播放器、测试与旧装配）。 */
        val NONE = EpisodeUnlockSignal(unlocked = false, consume = {})
    }
}

/**
 * 支付页该不该自动返回：只有单集买断成功才返回。
 *
 * 会员/充值买完要留在支付页看订单结果（Hero 显示已开通与到期日，订单区块也要能点兑换），
 * 跟着自动返回会让用户看不到自己刚买到的东西。抽成纯函数是为了这条判断能被单测覆盖。
 */
internal fun shouldLeaveAfterPurchase(isEpisodeMode: Boolean, unlocked: Boolean): Boolean =
    isEpisodeMode && unlocked

/** 先写结果再退回：`previousBackStackEntry` 必须在 pop 之前取，pop 之后就指向别处了。 */
internal fun NavHostController.popWithEpisodeUnlocked() {
    previousBackStackEntry?.savedStateHandle?.set(RESULT_EPISODE_UNLOCKED, true)
    popBackStack()
}

/**
 * 订阅支付页写回上一页的"本集已解锁"信号。
 *
 * 用 `getStateFlow` 订阅而不是在组合里读一次值：支付页盖在上面时本页可能仍处于组合中，
 * 只在组合期读值会漏掉那次写入（不会因此重组）。[EpisodeUnlockSignal.consume] 用
 * `remember` 固定实例，避免每次重组换一个 lambda 让下游的 `LaunchedEffect` 白跑。
 */
@Composable
internal fun rememberEpisodeUnlockSignal(handle: SavedStateHandle): EpisodeUnlockSignal {
    val unlockedState = remember(handle) { handle.getStateFlow(RESULT_EPISODE_UNLOCKED, false) }
    val unlocked = unlockedState.collectAsStateWithLifecycle().value
    val consume = remember(handle) { { handle.clearEpisodeUnlocked() } }
    return remember(unlocked, consume) { EpisodeUnlockSignal(unlocked, consume) }
}

/**
 * 清掉信号：一次购买只该触发一次重取地址。
 *
 * 写回 false 而不是删 key：`getStateFlow` 订阅的就是这个 key，清成 false 订阅方立刻
 * 收到"没解锁"，比 remove 之后各处的默认值猜想要直白。
 */
internal fun SavedStateHandle.clearEpisodeUnlocked() {
    this[RESULT_EPISODE_UNLOCKED] = false
}

/**
 * 收到解锁信号后重查一次闸门：两个播放入口（独立播放页、详情页内嵌）共用这一份。
 *
 * 为什么不走 `onRetryClick`：`retryPlayback` 只清失败集合并拿**手上这份详情**重解析，
 * 而付费墙打开时服务端把这一集的 `urls[].url` 全置空，重解析必然"全线解析失败"。
 * 解锁必须重新查权限、由 `updateAccess` 换新地址后再起播——就是 [refresh] 这条路
 * （与"看完广告回来"同一个 `rememberGateRefresh`）。两个入口共用本函数，
 * 才不会出现"一个入口会刷、另一个忘了刷"的分叉。
 *
 * 消费会让信号变 false、[LaunchedEffect] 的 key 随之变化；重查放在
 * [rememberCoroutineScope] 里，不会被那次 key 变化取消掉。
 */
@Composable
internal fun EpisodeUnlockReload(signal: EpisodeUnlockSignal, refresh: suspend () -> Unit) {
    val scope = rememberCoroutineScope()
    LaunchedEffect(signal.unlocked) {
        if (!signal.unlocked) return@LaunchedEffect
        // 读一次就清：转屏、返回重进都不该再触发一次重取地址
        signal.consume()
        scope.launch { refresh() }
    }
}

/**
 * 支付页的单集成功出口。
 *
 * 消费信号与返回都放在这里：`PayScreen` 只认状态与事件、不持有 NavController
 * （AGENTS.md 第 1 节），跳转留给 `:app`。
 */
@Composable
internal fun EpisodeUnlockExit(leave: Boolean, onConsumed: () -> Unit, onLeave: () -> Unit) {
    LaunchedEffect(leave) {
        if (!leave) return@LaunchedEffect
        // 先消费再返回：不留常驻标记，下次打开支付页不会拿着上一单的结果直接弹出。
        // 两者之间没有挂起点，消费引起的重组不会把这次返回取消掉。
        onConsumed()
        onLeave()
    }
}

/**
 * 支付页装配：订阅状态，只对单集买断成功自动返回。
 *
 * 写在这个文件而不是 `AppDestinations` 里，一是让支付目的地保持一屏能读完，
 * 二是把"买完怎么回播放页"的整条约定收在一处。
 */
@Composable
internal fun PayEpisodeExit(nav: NavHostController, viewModel: PayViewModel) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    EpisodeUnlockExit(
        leave = shouldLeaveAfterPurchase(state.isEpisodeMode, state.episodeUnlocked),
        onConsumed = viewModel::consumePurchaseSignals,
        onLeave = nav::popWithEpisodeUnlocked,
    )
}

/**
 * 同理：会员开通成功自动返回。
 *
 * 用户点「开通会员」时正在看某部剧，付完钱还停在付费页，得自己返回再点播放——
 * 返回时带同一个解锁信号，播放页据此重查闸门继续播。
 * 只在 [PayUiState.membershipActivated] 为真时触发：老会员随手点进付费页不会被立刻踢回。
 */
@Composable
internal fun PayMemberExit(nav: NavHostController, viewModel: PayViewModel) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    EpisodeUnlockExit(
        leave = !state.isEpisodeMode && state.membershipActivated,
        onConsumed = viewModel::consumePurchaseSignals,
        onLeave = nav::popWithEpisodeUnlocked,
    )
}

/**
 * 支付页的两个成功出口 + 回跳查单，挂在同一个地方。
 *
 * - 单集买断成功：写结果给上一页并自动退回播放页；
 * - 会员开通成功：同样自动返回（付费页不是终点，用户要回去接着看）；
 * - ON_RESUME：从浏览器回跳时页面不会重建，靠它查一次订单并同步登录态。
 *
 * 收成一个函数是给 [payDestination] 减行：那边已经在 40 行的门槛上，
 * 每次加一行都要重新算一遍，不如把"成功后怎么走"整块放这里。
 */
@Composable
internal fun PaySuccessExits(nav: NavHostController, viewModel: PayViewModel) {
    PayEpisodeExit(nav = nav, viewModel = viewModel)
    PayMemberExit(nav = nav, viewModel = viewModel)
    LifecycleEventEffect(Lifecycle.Event.ON_RESUME) {
        viewModel.onReturnedFromPayment()
        viewModel.syncSession()
    }
}

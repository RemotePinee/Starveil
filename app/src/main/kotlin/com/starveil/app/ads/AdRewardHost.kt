package com.starveil.app.ads

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.style.TextAlign
import coil3.compose.AsyncImage
import com.starveil.core.common.AppResult
import com.starveil.core.common.ad.AdGateway
import com.starveil.core.common.ad.AdOutcome
import com.starveil.core.common.ad.AdPlacement
import com.starveil.core.common.ad.AdPlacements
import com.starveil.core.common.ad.AdSlot
import com.starveil.core.data.AdUnlockRepository
import com.starveil.core.designsystem.component.LocalAdClick
import com.starveil.core.designsystem.component.StarveilDialog
import com.starveil.core.designsystem.LoginReason
import com.starveil.core.designsystem.LocalLoginPrompt
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.Spacing
import com.starveil.core.model.AdSession
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/**
 * 广告运行期依赖。
 *
 * 网关（聚合 SDK 出口）与激励解锁仓库总是一起被用到，合成一个参数传进 [AdHost]：
 * 分开写只会让宿主函数的参数个数越过 detekt 的上限，没有别的收益。
 */
internal data class AdRuntime(
    val gateway: AdGateway,
    val unlock: AdUnlockRepository,
)

/** 一次直投播放：服务端会话 + 服务端认定要看满的秒数。 */
internal data class RewardPlayback(
    val session: AdSession,
    val minSeconds: Int,
)

/** 正在播的那条直投视频：播放参数 + 看完之后交给谁。 */
internal data class RewardVideoShow(
    val playback: RewardPlayback,
    val onFinished: () -> Unit,
)

/**
 * 正在播的那条直投图片。
 *
 * 图片与视频同一条口径：**先领服务端会话，看满后由 `v1.ad/complete` 写解锁记录**。
 * 不存在"本地倒计时看完就算解锁"的路径——那种实现谁都能绕过，也不会有任何凭证。
 */
internal data class RewardImageShow(
    val playback: RewardPlayback,
    val onFinished: () -> Unit,
)

/**
 * 激励位的分流与状态机：视频 → 图片 → 聚合 SDK → 不弹。
 *
 * 视频优先：后台配了直投视频就必须走视频（`ads.hasRewardVideo`），没配才轮到图片。
 * 两个直投出口都要先签服务端会话（`v1.ad/session`），签不出来时**不冒充"看完"**：
 * 游客唤起登录组件，网络/服务端异常给可重试的失败态。
 * 解锁放行始终只认服务端 `complete` 的返回值，这里不写任何本地标记。
 */
internal class RewardHost(
    private val ads: AdPlacements,
    private val runtime: AdRuntime,
    private val scope: CoroutineScope,
) {
    /** 非空时视频浮层盖住整页。 */
    var video by mutableStateOf<RewardVideoShow?>(null)
        private set

    /** 直投图片浮层；与 [video] 互斥。 */
    var image by mutableStateOf<RewardImageShow?>(null)
        private set

    /** 领会话的网络往返期间为真，给用户一个"点了有反应"的过渡层。 */
    var loading by mutableStateOf(false)
        private set

    /** 未登录：服务端拒签会话，解锁不可能成立，唤起登录组件而不是发请求。 */
    var needLogin by mutableStateOf(false)
        private set

    /** 加载/结算失败的原因；null 表示没有失败。 */
    var failure by mutableStateOf<String?>(null)
        private set

    /** 这次点击要做的事，重试时复用它。 */
    private var pending: (() -> Unit)? = null

    /** 交给 `LocalRewardAd` 的入口。 */
    fun start(onFinished: () -> Unit) {
        pending = onFinished
        needLogin = false
        failure = null
        when {
            ads.hasRewardVideo -> startVideo(onFinished)
            ads.reward.drawable -> startImage(onFinished)
            runtime.gateway.isReady(AdSlot.REWARD) -> startGateway(onFinished)
            // 直投素材与 SDK 都没有：什么都不弹，解锁按钮本身也不会出现
            else -> Unit
        }
    }

    fun closeVideo() {
        video = null
    }

    fun closeImage() {
        image = null
    }

    fun dismissLogin() {
        needLogin = false
    }

    fun dismissFailure() {
        failure = null
    }

    /** 失败后重试：复用上一次的点击目标重新领会话。 */
    fun retry() {
        val again = pending ?: return
        failure = null
        start(again)
    }

    /** 直投视频：领服务端会话，成功才出画。 */
    private fun startVideo(onFinished: () -> Unit) {
        if (loading) return
        val target = targetOrLogin() ?: return
        loading = true
        scope.launch {
            val session = sessionOrNull(target)
            loading = false
            if (session != null) {
                video = RewardVideoShow(playbackOf(session), onFinished)
            } else {
                // 有视频素材却签不出会话：给失败态，绝不拿图片或本地倒计时冒充
                failure = MSG_SESSION_FAILED
            }
        }
    }

    /** 直投图片：同样先领服务端会话，签到才出画。 */
    private fun startImage(onFinished: () -> Unit) {
        if (loading) return
        val target = targetOrLogin() ?: return
        loading = true
        scope.launch {
            val session = sessionOrNull(target)
            loading = false
            if (session != null) {
                image = RewardImageShow(playbackOf(session), onFinished)
            } else {
                failure = MSG_SESSION_FAILED
            }
        }
    }

    private fun startGateway(onFinished: () -> Unit) {
        scope.launch {
            if (runtime.gateway.show(AdSlot.REWARD) == AdOutcome.Completed) onFinished()
        }
    }

    /** 取点击目标；游客或入口没写目标集时置 [needLogin]，由界面唤起登录组件。 */
    private fun targetOrLogin(): AdRequestContext? {
        val target = RewardRequestContext.snapshot()
        if (target == null) needLogin = true
        return target
    }

    private suspend fun sessionOrNull(target: AdRequestContext): AdSession? =
        (runtime.unlock.startSession(target.vodId, target.episodeNumber) as? AppResult.Success)?.value

    private fun playbackOf(session: AdSession): RewardPlayback = RewardPlayback(
        session = session,
        // 服务端没给秒数时退回广告位配置的默认值，避免"0 秒自动完成"
        minSeconds = session.seconds.takeIf { it > 0 } ?: ads.reward.rewardSeconds,
    )
}

/** 记住一份 [RewardHost]：状态与 scope 都随宿主的组合存活。 */
@Composable
internal fun rememberRewardHost(ads: AdPlacements, runtime: AdRuntime): RewardHost {
    val scope = rememberCoroutineScope()
    return remember(ads, runtime, scope) { RewardHost(ads = ads, runtime = runtime, scope = scope) }
}

/** 挂载激励浮层。三者互斥，同一时刻最多一个非空。 */
@Composable
internal fun RewardOverlay(host: RewardHost, creative: AdPlacement, repository: AdUnlockRepository) {
    host.video?.let { show ->
        RewardVideoOverlay(
            playback = show.playback,
            repository = repository,
            onClose = host::closeVideo,
            onFinished = {
                host.closeVideo()
                show.onFinished()
            },
        )
    }
    host.image?.let { show ->
        RewardImageOverlay(
            creative = creative,
            show = show,
            repository = repository,
            onClose = host::closeImage,
        )
    }
    if (host.loading) RewardLoadingOverlay()
    // 未登录：直接唤起全站登录组件（与收藏/积分同一条路），不另造本地提示
    val loginPrompt = LocalLoginPrompt.current
    LaunchedEffect(host.needLogin) {
        if (host.needLogin) {
            host.dismissLogin()
            loginPrompt.show(LoginReason.PLAY)
        }
    }
    host.failure?.let { reason ->
        RewardNoticeDialog(
            title = MSG_FAILED_TITLE,
            body = reason,
            onRetry = host::retry,
            onDismiss = host::dismissFailure,
        )
    }
}

/**
 * 直投图片版激励浮层。
 *
 * 与视频版共用 [RewardAdTopBar] / [RewardAdActionBar]：左上「广告」角标、
 * 右上关闭 / 领取、看满后主按钮变「领取奖励」。
 *
 * 秒数由服务端会话给（`v1.ad/session` 的 `seconds`），每秒上报进度，看满走 `complete`。
 * 图没落地不扣秒：加载时间不该算进观看时长。
 */
@Composable
private fun RewardImageOverlay(
    creative: AdPlacement,
    show: RewardImageShow,
    repository: AdUnlockRepository,
    onClose: () -> Unit,
) {
    val token = show.playback.session.token
    val total = show.playback.minSeconds
    val openLanding = LocalAdClick.current
    val scope = rememberCoroutineScope()
    val state = remember(token) { ImageAdState(token = token, total = total, repository = repository) }
    // 看满后的出口：先收浮层，再把控制权交回调用方（它会重查闸门）
    val onFinished: () -> Unit = {
        onClose()
        show.onFinished()
    }
    val claimer = remember(token) { RewardClaimer(token, repository, scope, onFinished) }
    val claim: () -> Unit = { claimer.claim(total) }
    LaunchedEffect(state.artworkReady, token) { state.runCountdown() }
    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(starveilExtraColors.scrimStrong),
    ) {
        AsyncImage(
            model = creative.imageUrl,
            contentDescription = creative.title.ifBlank { "激励广告" },
            contentScale = ContentScale.Crop,
            onSuccess = { state.onLoaded() },
            modifier = Modifier
                .fillMaxSize()
                .clickable { if (creative.clickUrl.isNotBlank()) openLanding(creative.clickUrl) },
        )
        RewardAdTopBar(
            finished = state.finished,
            // 没看满：关闭先确认；看满：直接结算（与底部按钮同一个动作）
            onRequestClose = { state.requestClose(claim) },
            onClaim = claim,
            modifier = Modifier.align(Alignment.TopCenter),
        )
        RewardAdActionBar(
            spec = RewardAdBarSpec(
                status = imageStatusOf(state.finished),
                message = claimer.message,
                actionLabel = imageActionOf(
                    finished = state.finished,
                    submitting = claimer.submitting,
                    remain = state.remain,
                ),
                actionEnabled = state.finished && !claimer.submitting,
                emphasized = state.finished,
                onAction = { if (state.finished) claim() },
            ),
            modifier = Modifier.align(Alignment.BottomCenter),
        )
    }
    if (state.confirmGiveUp) {
        RewardGiveUpDialog(
            onDismiss = { state.confirmGiveUp = false },
            onConfirm = {
                state.confirmGiveUp = false
                onClose()
            },
        )
    }
}

/**
 * 直投图片浮层的倒计时状态：图没落地不扣秒，落地后每秒推进并上报。
 *
 * 收成类而不是散在 Composable 里：`if (!artworkReady) return` + `while`
 * 再配上结算与关闭的分支，复杂度会直接顶到 detekt 阈值。
 */
private class ImageAdState(
    private val token: String,
    private val total: Int,
    private val repository: AdUnlockRepository,
) {
    var remain by mutableIntStateOf(total)
        private set
    var artworkReady by mutableStateOf(false)
        private set
    var confirmGiveUp by mutableStateOf(false)

    val finished: Boolean get() = remain <= 0

    fun onLoaded() {
        artworkReady = true
    }

    /** 图落地后每秒推进并上报；中途关掉没有 complete，服务端不会写解锁记录。 */
    suspend fun runCountdown() {
        if (!artworkReady) return
        while (remain > 0) {
            delay(COUNTDOWN_TICK_MS)
            remain -= 1
            repository.reportProgress(token, total - remain)
        }
    }

    /** 看满后关闭 = 领取；没看满才弹二次确认。 */
    fun requestClose(claim: () -> Unit) {
        if (finished) claim() else confirmGiveUp = true
    }
}

private fun imageStatusOf(finished: Boolean): String = if (finished) AD_DONE else AD_WATCHING

private fun imageActionOf(finished: Boolean, submitting: Boolean, remain: Int): String = when {
    submitting -> AD_CLAIMING
    finished -> ACTION_CLAIM
    else -> "还需观看 $remain 秒"
}

/** 失败引导：一句原因 + 重试 / 取消。 */
@Composable
private fun RewardNoticeDialog(
    title: String,
    body: String,
    onRetry: () -> Unit,
    onDismiss: () -> Unit,
) {
    StarveilDialog(onDismissRequest = onDismiss) {
        Text(
            text = title,
            style = MaterialTheme.typography.titleMedium,
            color = MaterialTheme.colorScheme.onSurface,
            textAlign = TextAlign.Center,
            modifier = Modifier.fillMaxWidth(),
        )
        Spacer(Modifier.height(Spacing.sm))
        Text(
            text = body,
            style = MaterialTheme.typography.bodyMedium,
            color = starveilExtraColors.textMuted,
            textAlign = TextAlign.Center,
            modifier = Modifier.fillMaxWidth(),
        )
        Spacer(Modifier.height(Spacing.lg))
        Button(onClick = onRetry, modifier = Modifier.fillMaxWidth()) {
            Text("重试")
        }
        TextButton(onClick = onDismiss, modifier = Modifier.fillMaxWidth()) {
            Text("取消")
        }
    }
}

/**
 * 开会话时的过渡层。
 *
 * 点击到出画之间隔着一次网络往返，不给反馈会让用户以为按钮没生效而反复点。
 */
@Composable
private fun RewardLoadingOverlay() {
    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(starveilExtraColors.scrimStrong),
        contentAlignment = Alignment.Center,
    ) {
        Column(horizontalAlignment = Alignment.CenterHorizontally) {
            CircularProgressIndicator(color = starveilExtraColors.onImage)
            Text(
                text = "广告加载中…",
                style = MaterialTheme.typography.bodyMedium,
                color = starveilExtraColors.onImage,
                modifier = Modifier.padding(top = Spacing.md),
            )
        }
    }
}

private const val COUNTDOWN_TICK_MS = 1_000L
private const val AD_WATCHING = "观看广告，解锁本集"
private const val AD_DONE = "广告已看完"
private const val AD_CLAIMING = "结算中…"
private const val MSG_SESSION_FAILED = "广告加载失败，请稍后重试"
private const val MSG_FAILED_TITLE = "广告暂时不可用"

/** 看满后的主按钮文案：与视频版共用同一个词，用户两边的行为一致。 */
private const val ACTION_CLAIM = "领取奖励"

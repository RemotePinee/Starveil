package com.starveil.app.navigation

import android.content.Context
import android.graphics.Rect
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.ui.Modifier
import androidx.compose.ui.layout.LayoutCoordinates
import androidx.compose.ui.layout.boundsInWindow
import com.starveil.app.floating.FloatingPlayerManager
import com.starveil.app.floating.FloatingSessionTracker
import com.starveil.app.floating.FloatingSession
import com.starveil.core.designsystem.LoginPrompt
import com.starveil.core.designsystem.LoginReason
import com.starveil.core.model.PlaybackPhase
import com.starveil.feature.player.Media3Player
import com.starveil.feature.player.PlayerEvent
import com.starveil.feature.player.PlayerViewModel
import kotlin.math.roundToInt

private const val PLAYER_ASPECT_RATIO = 16f / 9f

/** 接管已在小窗中正常出流的媒体源，避免返回详情页时重复探测/重新缓冲。 */
internal fun syncActiveStreamIfPrepared(
    engine: Media3Player,
    viewModel: PlayerViewModel,
    load: GateLoad.Ready,
) {
    val session = FloatingSessionTracker.currentSession
    val activeUrl = engine.currentUrl
    val takeOver = session != null &&
        activeUrl != null &&
        session.matches(load.request) &&
        engine.isPreparedFor(activeUrl, engine.currentAudioUrl) &&
        viewModel.state.value.phase.isRestorable()
    if (takeOver && activeUrl != null) {
        viewModel.attachActiveStream(activeUrl, engine.currentHeaders, engine.mediaPlayer.isPlaying)
    }
}

/** 小窗里的会话是不是这一部、这一线路、这一集。 */
private fun FloatingSession.matches(req: PlayerRequest): Boolean =
    vodId == req.vod.id && sourceIndex == req.sourceIndex && episodeIndex == req.episodeIndex

/**
 * 哪些阶段允许被"已在小窗出流的引擎"直接接管。
 *
 * Idle：首次进来或会话被清；Parsing / Failed：从小窗回来时可能停在这两个中间态，
 * 不接管就会重新探测一遍。Blocked 是试看闸门的结果、Playing/Paused 已经真的有会话，都不碰。
 */
private fun PlaybackPhase.isRestorable(): Boolean =
    this is PlaybackPhase.Idle || this is PlaybackPhase.Parsing || this is PlaybackPhase.Failed

/**
 * 把播放器画面在窗口里的矩形报给 app 层。
 *
 * 只在小窗动画里用到（起飞/回落锚点）；宽高为 0 时（未布局/已离屏）不报，
 * 免得拿到一个 0×0 的锚点把动画缩成一条线。
 */
internal fun notifyPlayerBounds(
    coordinates: LayoutCoordinates,
    isPlaying: Boolean,
    reporter: PlayerBoundsReporter,
) {
    val bounds = coordinates.boundsInWindow()
    if (bounds.width <= 0f || bounds.height <= 0f) return
    reporter.report(
        Rect(
            bounds.left.roundToInt(),
            bounds.top.roundToInt(),
            bounds.right.roundToInt(),
            bounds.bottom.roundToInt(),
        ),
        isPlaying,
    )
}

internal fun dispatchInlineEvent(
    event: PlayerEvent,
    callbacks: InlinePlayerCallbacks,
    context: Context,
    loginPrompt: LoginPrompt,
) {
    when (event) {
        PlayerEvent.RequestUpgrade -> callbacks.onUpgrade()
        PlayerEvent.DanmuNeedLogin -> loginPrompt.show(LoginReason.COMMENT)
        else -> context.showPlayerEvent(event)
    }
}

/** 内嵌播放区的尺寸：铺满（全屏 / 画中画）或 16:9 半屏。 */
internal fun inlineStageModifier(fillStage: Boolean): Modifier =
    if (fillStage) Modifier.fillMaxSize() else Modifier.fillMaxWidth().aspectRatio(PLAYER_ASPECT_RATIO)

/** 离开内嵌播放器时清理悬浮会话。进悬浮窗或正在接回时不清除。 */
internal fun clearSessionIfOwned(vodId: Int) {
    if (FloatingPlayerManager.isFloating || FloatingPlayerManager.isReturningToDetail) return
    if (FloatingSessionTracker.currentSession?.vodId == vodId) {
        FloatingSessionTracker.currentSession = null
    }
}

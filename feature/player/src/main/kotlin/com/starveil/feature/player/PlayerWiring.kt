package com.starveil.feature.player

import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import kotlinx.coroutines.delay
import androidx.media3.common.Player
import com.starveil.core.model.PlaybackPhase

/** 位置采样间隔：进度条刷新、试看闸门与观看时长记账共用这一档。 */
private const val POSITION_TICK_MS = 500L

/**
 * ExoPlayer 的地址、播控与位置采样同步。
 *
 * 只做"状态 → 播放器"的推流，不改 [Media3Player] 的装载逻辑（双流合并留在那边）。
 */
@Composable
internal fun PlayerEngineEffects(engine: Media3Player, state: PlayerUiState, viewModel: PlayerViewModel) {
    val url = state.url
    val audioUrl = state.audioUrl
    val isPlaying = rememberUpdatedState(state.isPlaying)

    LaunchedEffect(url, audioUrl, state.headers) {
        if (url == null) return@LaunchedEffect
        if (!engine.isPreparedFor(url, audioUrl)) {
            engine.prepare(url, state.headers, audioUrl)
            if (isPlaying.value) engine.play()
        }
    }
    PlayerSeekEffect(engine, state, viewModel)
    PlayerPlayPauseEffect(engine, state)
    LaunchedEffect(state.speed) { engine.setSpeed(state.speed) }
    LaunchedEffect(url) {
        while (url != null) {
            // IDLE 时 position 恒为 0：报上去会让进度条先跳回开头（"切回来闪一下"）。
            // 但缓冲中不能整个停报——那会让进度条卡住、试看判定也被推迟到缓冲结束。
            val pState = engine.mediaPlayer.playbackState
            val position = engine.currentPositionMs
            val shouldReport = when (pState) {
                Player.STATE_READY -> true
                Player.STATE_BUFFERING -> position > 0L
                else -> false
            }
            if (shouldReport) {
                viewModel.onProgress(position, engine.durationMs, isPlaying.value)
            }
            delay(POSITION_TICK_MS)
        }
    }
    PlayerBridgeEffect(engine, viewModel)
}

@Composable
private fun PlayerSeekEffect(
    engine: Media3Player,
    state: PlayerUiState,
    viewModel: PlayerViewModel,
) {
    val url = state.url
    val audioUrl = state.audioUrl
    val pendingSeekMs = state.pendingSeekMs
    LaunchedEffect(url, pendingSeekMs) {
        if (url == null) return@LaunchedEffect
        if (pendingSeekMs > 0L) {
            engine.seekTo(pendingSeekMs)
            viewModel.onSeekConsumed()
        } else if (!engine.isPreparedFor(url, audioUrl)) {
            val resume = viewModel.currentPositionMs
            if (resume > 0L) engine.seekTo(resume)
        }
    }
}

/** 播放器回调 → ViewModel。业务判断留在 ViewModel，这里只做转发。 */
@Composable
private fun PlayerBridgeEffect(engine: Media3Player, viewModel: PlayerViewModel) {
    val bridge = remember(viewModel) { PlayerBridge(viewModel) }
    DisposableEffect(engine, bridge) {
        engine.setListener(bridge)
        // 缓存命中或引擎先于监听挂载进入 STATE_READY 时同步一次，避免 isBuffering 永久滞留 true
        if (engine.mediaPlayer.playbackState == Player.STATE_READY) {
            viewModel.onBufferingChanged(false)
        }
        onDispose { engine.setListener(null) }
    }
}

private class PlayerBridge(private val viewModel: PlayerViewModel) : Media3Player.Listener {

    override fun onPlaybackStateChanged(isBuffering: Boolean) = viewModel.onBufferingChanged(isBuffering)

    override fun onEnded() = viewModel.onPlaybackEnded()

    override fun onError(message: String) = viewModel.onPlaybackError(message)

    /** 403 = 签名地址过期：重拉一次地址，成功了就不落错误态（见 [PlayerViewModel.onPlaybackAuthExpired]）。 */
    override fun onAuthExpired(): Boolean = viewModel.onPlaybackAuthExpired()
}

/** 回调集合 → ViewModel；拖动进度必须同时写页面状态与播放器位置。 */
internal fun playerActions(viewModel: PlayerViewModel, engine: Media3Player): PlayerActions = PlayerActions(
    onPlayPause = viewModel::onPlayPauseClick,
    onSeekTo = { positionMs -> seekBoth(viewModel, engine, positionMs) },
    onSpeedSelected = viewModel::onSpeedSelected,
    onFullscreenToggle = viewModel::onFullscreenToggle,
    onSwitchLine = viewModel::onSwitchLineClick,
    onSourceSelected = viewModel::onSourceSelected,
    onEpisodeSelected = viewModel::onEpisodeSelected,
    onRetry = viewModel::onRetryClick,
    onUpgrade = viewModel::onUpgradeClick,
    onBuy = viewModel::onBuyClick,
    onSendDanmu = { text, colorHex, type -> viewModel.sendDanmu(text, colorHex, type) },
)

@Composable
private fun PlayerPlayPauseEffect(engine: Media3Player, state: PlayerUiState) {
    val isBlocked = state.phase is PlaybackPhase.Blocked
    val shouldPlay = state.isPlaying && !isBlocked
    LaunchedEffect(shouldPlay, isBlocked) {
        if (isBlocked) {
            engine.pause()
        } else if (shouldPlay) {
            if (!engine.mediaPlayer.isPlaying) engine.play()
        } else {
            engine.pause()
        }
    }
}

/** 拖动进度：页面状态与播放器位置必须同时更新，拦截时直接暂停并阻止底层解码越界。 */
internal fun seekBoth(viewModel: PlayerViewModel, engine: Media3Player, positionMs: Long) {
    val blocked = viewModel.onSeekTo(positionMs)
    if (blocked) {
        engine.pause()
    } else {
        engine.seekTo(positionMs)
    }
}

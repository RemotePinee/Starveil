package com.starveil.app

import com.starveil.core.common.AppResult
import com.starveil.core.data.PlaybackRepository
import com.starveil.feature.player.ProgressSink

/**
 * 播放进度出口：把"看了多少秒"和"看到第几秒"落到仓库。
 *
 * 单独成文件是因为 AppContainer 已经贴着行数上限，而这段实现只依赖
 * [PlaybackRepository]，与容器里其它装配没有任何耦合。
 */
internal class RepositoryProgressSink(
    private val playbackRepository: PlaybackRepository,
) : ProgressSink {

    override suspend fun reportWatchedSeconds(
        sourceIndex: Int,
        episodeIndex: Int,
        seconds: Long,
    ): AppResult<Unit> = playbackRepository.reportWatchedSeconds(seconds)

    override suspend fun savePosition(
        vodId: Int,
        sourceIndex: Int,
        episodeIndex: Int,
        positionSec: Int,
        vodName: String,
        vodPic: String,
    ): AppResult<Unit> = playbackRepository.saveProgress(
        vodId = vodId,
        sourceIndex = sourceIndex,
        episodeIndex = episodeIndex,
        positionSec = positionSec,
        vodName = vodName,
        vodPic = vodPic,
    )
}

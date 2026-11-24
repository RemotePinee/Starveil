package com.starveil.app.floating

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import com.starveil.core.model.TrySeeGate
import com.starveil.feature.player.Media3Player

/** 当前小窗播放会话的元数据与引擎实例。 */
data class FloatingSession(
    val vodId: Int,
    val title: String,
    val cover: String = "",
    val sourceIndex: Int = 0,
    val episodeIndex: Int = 0,
    val engine: Media3Player,
    val gate: TrySeeGate? = null,
)

/** 跟踪当前页面活跃的播放器会话，供小窗管理器接管。 */
object FloatingSessionTracker {
    var currentSession: FloatingSession? by mutableStateOf(null)
}

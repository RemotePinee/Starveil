package com.starveil.feature.player

import android.os.SystemClock
import com.starveil.core.common.AppResult
import com.starveil.core.model.Danmu
import com.starveil.core.model.PlayStream
import com.starveil.core.model.TrySeeAccess
import kotlinx.coroutines.CoroutineScope
import com.starveil.core.model.DanmuTarget
import com.starveil.core.model.Vod

/** 一条待绘制的弹幕：文本 + 轨道 + 绝对时间轴位置（毫秒，与播放位置同一口径）。 */
data class DanmuItem(
    val text: String,
    val lane: Int = 0,
    val atTimeMs: Long = 0L,
    /**
     * 排轨优先级：0 = 本站用户弹幕（`v1.danmu`），1 = 解析站官方弹幕。
     *
     * 用户弹幕大多是自己发的、要看得到，所以先占轨道；官方弹幕量大，只填剩余空位，
     * 不能把本站那批挤掉。
     */
    val priority: Int = PRIORITY_USER,
    /** 弹幕颜色（`#RRGGBB` / `RRGGBB`）；null 用默认白。发送时选的颜色必须原样带到这里。 */
    val colorHex: String? = null,
    /**
     * 展示方式：0 滚动 / 1 顶部 / 2 底部（服务端 `danmaku_type`）。
     *
     * 映射、合并、渲染三处都按这个字段走：顶部/底部是固定停顿的居中弹幕，
     * 不参与滚动轨道排布（见 [DanmuLayer]）。
     */
    val type: Int = TYPE_SCROLL,
    /**
     * 自己刚发、还没过审的弹幕：服务端只把它回给作者本人（`pending`）。
     * 绘制层据此弱化，避免"我发了但别人看不见"被当成已经公开。
     */
    val pending: Boolean = false,
) {
    companion object {
        const val PRIORITY_USER = 0
        const val PRIORITY_OFFICIAL = 1

        /** 展示方式，对应服务端 `danmaku_type`。 */
        const val TYPE_SCROLL = 0
        const val TYPE_TOP = 1
        const val TYPE_BOTTOM = 2
    }
}

/**
 * 单条解析线路的探测。
 *
 * 是隐藏 WebView 嗅探，本期不迁 WebView
 * （开了文件访问与证书放行，见 docs/security.md 第 1 节），只保留可注入的接口，
 * 真实嗅探实现由 :app 侧后续提供。
 */
interface LineProbe {
    /**
     * 返回一条流；B 站双流会带 [PlayStream.audioUrl]，单流平台为 null。
     * 返回 null 表示这条线路失败，交给状态机换线。
     */
    /**
     * @param json 该入口是否返回 JSON（来自后台显式配置的 `parse_json_url`）。
     *   为 true 时实现必须走 HTTP 直取，**不要**再按 URL 标记猜——
     *   `https://api.x/jx.php?url=` 这种地址看不出类型，靠猜必然错。
     */
    suspend fun probe(targetIndex: Int, target: String, vodUrl: String, json: Boolean): PlayStream?
}

/**
 * 观看进度上报出口。
 *
 * 接口定义在本模块（不新增网络接口），实现放在 :app 的 DI 容器里调仓库，
 * feature 模块不允许直连 HTTP（AGENTS.md 第 4 节）。
 */
interface ProgressSink {

    /** 观看时长（积分 / 任务口径），[seconds] 是本次新增秒数。 */
    suspend fun reportWatchedSeconds(
        sourceIndex: Int,
        episodeIndex: Int,
        seconds: Long,
    ): AppResult<Unit>

    /**
     * 保存播放位置（秒），用于「观看记录」与「断点续播」。
     *
     * 默认空实现：观看时长与位置是两个后端表，测试 fake 不关心位置时不用跟着补。
     */
    suspend fun savePosition(
        vodId: Int,
        sourceIndex: Int,
        episodeIndex: Int,
        positionSec: Int,
        vodName: String = "",
        vodPic: String = "",
    ): AppResult<Unit> = AppResult.Success(Unit)
}

/**
 * 弹幕数据出口。
 *
 * 接口定义在本模块，:app 用 :core:data 的实现注入；feature 不直连仓库实现
 * （AGENTS.md 第 1 节依赖方向）。
 *
 * 三个坐标就是 `v1.danmu` 的 `vod_id` / `sid`(线路 id，PlaySource.sid) / `nid`(集下标)。
 * 弹幕只存在服务端自己这张表里，App 不再假设后台是哪套 CMS。
 */
interface DanmuSource {

    /** 拉取 [atTimeMs] 之后（含）的弹幕。 */
    suspend fun load(target: DanmuTarget, atTimeMs: Long): AppResult<List<Danmu>>

    /**
     * 拉官方弹幕（解析站下发的 `danmu` 地址，qilin-danmu）。
     *
     * 与 [load] 是两套数据：这里是平台官方弹幕，[load] 是本站用户弹幕。
     * 默认空实现，避免每个测试 fake 都要跟着补。
     */
    suspend fun fetchOfficial(url: String): AppResult<List<Danmu>> = AppResult.Success(emptyList())

    /**
     * 发送一条弹幕（`v1.danmu/add`）：审核通过后对其他人可见，本人立即上屏。
     *
     * [type] 是展示方式（0 滚动 / 1 顶部 / 2 底部）。默认值只写在接口上：
     * Kotlin 不允许 override 重复默认值，实现在 `:app` 的仓库适配器里。
     */
    suspend fun send(
        target: DanmuTarget,
        content: String,
        atTimeMs: Long,
        colorHex: String,
        type: Int = DanmuItem.TYPE_SCROLL,
    ): AppResult<Unit>
}

/** 时钟抽象：8 秒超时与 30 秒上报周期都按它算，测试注入假时钟。 */
fun interface PlayerClock {
    fun nowMs(): Long
}

/** 生产用时钟：单调时钟，避免系统时间被改写后超时判定跳变。 */
object SystemPlayerClock : PlayerClock {
    override fun nowMs(): Long = SystemClock.elapsedRealtime()
}

/**
 * ViewModel 依赖。
 *
 * [scope] 为 null 时用 viewModelScope；测试注入 TestScope 以便控制虚拟时间。
 * [trySeeAccess] / [trySeeSeconds] 来自服务端 `checkVodTrySee`（判定见 `TrySeeRules`），
 * 秒数是唯一口径，0 表示没有可看窗口。
 * [detailLoader] 是解锁后重取详情的入口（:app 注入 `VodRepository.detail`），
 * null 表示不重取，装配行为与旧版一致。
 */
data class PlayerDeps(
    val probe: LineProbe,
    val progressSink: ProgressSink,
    /** 起播计数（榜单热度）：一次进播放页记一次，失败静默。 */
    val playCount: PlayCountSink? = null,
    val clock: PlayerClock = SystemPlayerClock,
    val scope: CoroutineScope? = null,
    val trySeeAccess: TrySeeAccess = TrySeeAccess.FREE,
    val trySeeSeconds: Int = 0,
    val danmuSource: DanmuSource? = null,
    val detailLoader: VodDetailLoader? = null,
)

/**
 * 重新拉取影片详情。
 *
 * 付费墙打开时服务端把这一集的 `urls[].url` 全置空、解锁后才下发真实地址：进入页面时
 * 取到的那份详情里地址是空的，解锁后拿它重试只会"全线解析失败"。:app 在
 * `AppContainer.playerDeps` 里注入 `VodRepository.detail`——与首帧取详情是同一个入口。
 */
/**
 * 起播计数出口。
 *
 * 服务端把它累计成 `vod_play_daily`，榜单（日/周/月/总）就是这张表的时间窗求和。
 * 只在**真正开始播放**时调用一次；失败不重试，也不影响播放。
 */
fun interface PlayCountSink {
    suspend fun record(vodId: Int)
}

fun interface VodDetailLoader {
    suspend fun load(vodId: Int): AppResult<Vod>
}

/**
 * 一次性事件。走 Channel，不放 UiState（AGENTS.md 第 5 节）。
 */
sealed interface PlayerEvent {

    /** 试看闸门命中，UI 需要弹覆盖层。 */
    data class TrySeeBlocked(val access: TrySeeAccess) : PlayerEvent

    /** 用户点了「开通会员」。 */
    data object RequestUpgrade : PlayerEvent

    /** 用户点了「积分兑换」（旧「购买本集」）。 */
    data object RequestPurchase : PlayerEvent

    /** 播放器层面的错误（解码/网络），与线路解析失败区分开。 */
    data class PlaybackFailed(val message: String) : PlayerEvent

    /**
     * 弹幕发送失败；弹幕问题不改变播放状态，只提示一次。
     *
     * 未登录（HTTP 401）不走这里，见 [DanmuNeedLogin]。
     */
    data class DanmuFailed(val message: String) : PlayerEvent

    /**
     * 发弹幕时发现没登录：宿主弹登录层（`LoginReason.COMMENT`），不要当成服务异常。
     *
     * 独立一条事件而不是复用 [DanmuFailed] 的文案，是因为两者后面的动作完全不同：
     * 一个只提示，一个要把用户带去登录。
     */
    data object DanmuNeedLogin : PlayerEvent

    /** 播完自动接下一集：UI 提示"正在播下一集"，避免用户只看到一个转圈。 */
    data class AutoPlayNext(val episodeTitle: String) : PlayerEvent
}

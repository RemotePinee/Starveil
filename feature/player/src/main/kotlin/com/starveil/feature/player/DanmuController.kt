package com.starveil.feature.player

import com.starveil.core.common.AppError
import com.starveil.core.common.AppResult
import com.starveil.core.model.Danmu
import com.starveil.core.model.DanmuTarget
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

/**
 * 弹幕数据源与时间轴。
 *
 * 数据来源有两条，互不影响：
 * - 本站用户弹幕：服务端 `v1.danmu`（keyset 分页，一次拉整集）；
 * - 官方弹幕：解析站下发的 `danmu` 地址（qilin-danmu）。
 *
 * 两者都是**整集一次拉全**，本类只负责合并与去重，**不做轨道排布**——
 * 排布需要真实文字像素宽度，放在绘制层（[layoutDanmu]）算，见 [DanmuLayer]。
 *
 * 时间轴严格等于弹幕自身时间，不做任何错峰或延迟：弹幕必须对上画面。
 * 弹幕是"锦上添花"：拉取失败不改播放状态、不抛事件。
 */
internal class DanmuController(
    private val source: DanmuSource?,
    private val scope: CoroutineScope,
    private val videoRef: () -> DanmuTarget,
    /** 退避计时用单调时钟；测试注入假时钟，别读系统时间。 */
    private val clock: PlayerClock = SystemPlayerClock,
) {

    private val _items = MutableStateFlow<List<DanmuItem>>(emptyList())

    /** 整集弹幕，按时间升序；轨道由绘制层分配。 */
    val items: StateFlow<List<DanmuItem>> = _items.asStateFlow()

    /** 已拉到的弹幕；键带来源，避免本地发送与后端 id 撞车。 */
    private val buffer = LinkedHashMap<String, BufferedDanmu>()

    /** 切集缓存：回到刚看过的一集先铺画面，再后台拉一次原地覆盖。见 [DanmuSceneCache]。 */
    private val scenes = DanmuSceneCache()

    /** 已处理（拉成功，或重试用尽）的弹幕坐标；换了影片/源/集才重新拉。 */
    private var loadedRef: DanmuTarget? = null

    /** 已经用缓存铺过一次的坐标：同一集只铺一次，别每 500ms 把同一批重新推一遍。 */
    private var restoredRef: DanmuTarget? = null

    /** 连续失败次数与下次允许重试的时刻；成功后一起归零，换集由 [reset] 清空。 */
    private var failedAttempts = 0
    private var retryAtMs = 0L

    private var inFlight = false
    private var requestJob: Job? = null
    private var localSeq = 0

    /** 已请求过的官方弹幕地址：同一个地址只拉一次。 */
    private var officialUrl: String? = null

    /**
     * 播放位置采样（500ms 一次）。
     *
     * 本站弹幕一次给整集（keyset 分页由仓库层取完），所以每集只拉一次；
     * 顺带把整集列表推给 UI，位置本身由绘制层插值，不用逐帧回调。
     */
    fun onPosition() {
        val ref = videoRef()
        if (loadedRef == ref) return
        // 命中缓存先出画面：这一帧不等网络，切回刚看过的集不会再白屏几百毫秒
        restoreScene(ref)
        // 退避窗口内直接返回：失败后立刻重发，就是每 500ms 一份整集请求的重试风暴
        if (clock.nowMs() < retryAtMs) return
        loadAll()
    }

    /**
     * 官方弹幕（解析站 `danmu` 地址）：一次拉全量，按 url 去重。
     *
     * 拉失败静默——弹幕是锦上添花，用户弹幕那条链路不受影响。
     */
    fun ensureOfficial(url: String) {
        if (url == officialUrl) return
        officialUrl = url
        val api = source ?: return
        scope.launch {
            when (val result = api.fetchOfficial(url)) {
                is AppResult.Success -> {
                    result.value.forEach(::mergeOfficial)
                    publish()
                }

                is AppResult.Failure -> Unit
            }
        }
    }

    /**
     * 换集/换源：清掉**当前集**的运行时状态（缓冲、退避、官方弹幕、本地序号）。
     *
     * 不清 [scenes]：回到刚看过的一集要能立刻铺画面，那正是缓存存在的理由。
     */
    fun reset() {
        cancelRequest()
        buffer.clear()
        loadedRef = null
        restoredRef = null
        failedAttempts = 0
        retryAtMs = 0L
        officialUrl = null
        localSeq = 0
        _items.value = emptyList()
    }

    /**
     * 发送弹幕。成功先本地上屏再回调；失败只回调，由 ViewModel 转成一次性事件。
     *
     * [type] 既下发给服务端，也决定本地回显的位置——顶部/底部要立刻出现在对应位置，
     * 否则自己发的滚动条和刷新后的固定弹幕会对不上。
     */
    fun send(
        content: String,
        atTimeMs: Long,
        colorHex: String,
        type: Int = DanmuItem.TYPE_SCROLL,
        onResult: (AppResult<Unit>) -> Unit,
    ) {
        val api = source
        if (api == null) {
            onResult(AppResult.Failure(AppError.Unknown(null)))
            return
        }
        scope.launch {
            val result = api.send(videoRef(), content, atTimeMs, colorHex, type)
            // 本地回显必须带上同一条颜色与展示方式：否则自己发的先白、刷新后才变色或换位置
            if (result is AppResult.Success) showLocally(content, atTimeMs, colorHex, type)
            onResult(result)
        }
    }

    /** 拉整集弹幕；同一集只拉一次，失败按 1s/2s/4s 退避，次数用尽后本集不再自动重发。 */
    private fun loadAll() {
        val api = source ?: return
        val ref = videoRef()
        if (inFlight) return
        inFlight = true
        requestJob = scope.launch {
            when (val result = api.load(ref, NO_OFFSET_MS)) {
                is AppResult.Success -> onLoaded(ref, result.value)
                // 失败不静默吞掉整集：交给上面的退避，下一次采样到了再试
                is AppResult.Failure -> scheduleRetry(ref)
            }
            inFlight = false
            publish()
        }
    }

    /** 成功：合并整集、写缓存、记住坐标，并把退避状态清零。 */
    private fun onLoaded(ref: DanmuTarget, danmu: List<Danmu>) {
        danmu.forEach(::mergeUser)
        // 只在成功分支写缓存：失败覆盖会冲掉上一次的好数据（与快照口径一致）
        scenes.put(ref, danmu)
        loadedRef = ref
        failedAttempts = 0
        retryAtMs = 0L
    }

    /**
     * 缓存命中就把整集铺出来，网络回来再由 [onLoaded] 覆盖同键条目
     * （stale-while-revalidate，口径同 `PageSnapshotStore`）。
     *
     * 每集只铺一次，且铺完照常走 [loadAll]：弹幕是整集换批的数据，
     * 缓存只是把首帧提前，不能因此省掉那次刷新。
     */
    private fun restoreScene(ref: DanmuTarget) {
        if (restoredRef == ref) return
        restoredRef = ref
        val cached = scenes.get(ref) ?: return
        cached.forEach(::mergeUser)
        publish()
    }

    /**
     * 失败退避：间隔按 1s / 2s / 4s 翻倍，最多重试 [RETRY_DELAYS_MS] 次。
     *
     * 用尽后把坐标记成"已处理"：否则 [onPosition] 每 500ms 采样一次就会再发一份整集
     * 请求，网络差的时候等于把一个失败拖成持续轰炸。换集时 [reset] 清空，新集重新计数。
     */
    private fun scheduleRetry(ref: DanmuTarget) {
        failedAttempts += 1
        val delayMs = RETRY_DELAYS_MS.getOrNull(failedAttempts - 1)
        if (delayMs == null) {
            loadedRef = ref
            return
        }
        retryAtMs = clock.nowMs() + delayMs
    }

    /** 站内用户弹幕：排轨优先级更高，同内容同时间能压过官方那条。 */
    private fun mergeUser(danmu: Danmu) = merge(danmu, DanmuItem.PRIORITY_USER)

    /** 官方弹幕：量大，只吃剩下的空位，不能把本站用户的那条挤掉。 */
    private fun mergeOfficial(danmu: Danmu) = merge(danmu, DanmuItem.PRIORITY_OFFICIAL)

    /**
     * 两条来源共用一份合并逻辑。
     *
     * 键里保留来源前缀：站内 id 是自增主键、官方 id 是列表下标，两套 id 空间里同一个数字
     * 会指到两条不相干的弹幕。来源内部的重复靠 [publish] 的内容指纹兜住。
     */
    private fun merge(danmu: Danmu, priority: Int) {
        if (danmu.content.isBlank()) return
        val key = if (priority == DanmuItem.PRIORITY_OFFICIAL) {
            "o:${danmu.id}:${danmu.atTimeMs}"
        } else {
            // 站内 id 跨集可能复用，键里带上内容：同一秒的多条不会互相覆盖
            "s:${danmu.id}:${danmu.atTimeMs}:${danmu.content}"
        }
        buffer[key] = BufferedDanmu(
            displayAtMs = danmu.atTimeMs.coerceAtLeast(0L),
            content = danmu.content,
            priority = priority,
            colorHex = danmu.color,
            type = danmu.type,
            pending = danmu.status == Danmu.STATUS_PENDING,
        )
    }

    /**
     * 本地回显：颜色与展示方式跟发送时那条一致，避免"自己发的先白、刷新后才变色"。
     *
     * `pending = true` 是照抄服务端的语义——自己刚发的那条对服务端来说同样待审，
     * 绘制层据此画淡，别让人误以为已经公开给别人看了。
     */
    private fun showLocally(content: String, atTimeMs: Long, colorHex: String?, type: Int) {
        localSeq += 1
        buffer["local:$localSeq"] = BufferedDanmu(
            displayAtMs = atTimeMs.coerceAtLeast(0L),
            content = content,
            colorHex = colorHex,
            type = type,
            pending = true,
        )
        publish()
    }

    /**
     * 输出整集弹幕（按时间升序）。
     *
     * 轨道排布放在绘制层做（[layoutDanmu]）：那里才能拿到真实文字像素宽度，
     * 而宽度决定一条弹幕占用轨道多久；按窗口算会让每个窗口开头重新叠一批。
     *
     * 内容指纹去重也在这里：同一句"前面高能"从站内与官方各来一条、时间还一样时只画一条
     * （留优先级高的用户弹幕），否则两行一模一样的字会叠在一起飘过去。
     */
    private fun publish() {
        _items.value = buffer.values
            .groupBy { it.content to it.displayAtMs }
            .mapNotNull { (_, same) -> same.minByOrNull(BufferedDanmu::priority) }
            .sortedWith(compareBy({ it.displayAtMs }, { it.content }))
            .map { it.toItem() }
    }

    private fun cancelRequest() {
        requestJob?.cancel()
        requestJob = null
        inFlight = false
    }

    private companion object {
        /** 整集拉取，起点固定 0。 */
        const val NO_OFFSET_MS = 0L

        /** 失败后的重试间隔：1s / 2s / 4s；数组长度就是最多重试次数。 */
        val RETRY_DELAYS_MS = longArrayOf(1_000L, 2_000L, 4_000L)
    }
}

/** 缓冲里的弹幕：去重键 + 文本 + 时间轴位置（与播放位置同一口径）。 */
private data class BufferedDanmu(
    val displayAtMs: Long,
    val content: String,
    /** 0 = 本站用户弹幕，1 = 官方弹幕；排轨时用户弹幕先占位。 */
    val priority: Int = DanmuItem.PRIORITY_USER,
    /** 弹幕颜色（`#RRGGBB`）；null 用默认白。合法性由服务端/选择器保证，这里不归一。 */
    val colorHex: String? = null,
    /** 0 滚动 / 1 顶部 / 2 底部：透传给 [DanmuItem.type]。 */
    val type: Int = DanmuItem.TYPE_SCROLL,
    /** 待审：自己刚发、别人还看不到，绘制层画淡。 */
    val pending: Boolean = false,
)

/** 缓冲条目 → 绘制条目：字段一一对应，去重与排序在 [publish] 里已经做完。 */
private fun BufferedDanmu.toItem(): DanmuItem = DanmuItem(
    text = content,
    lane = 0,
    atTimeMs = displayAtMs,
    priority = priority,
    colorHex = colorHex,
    type = type,
    pending = pending,
)

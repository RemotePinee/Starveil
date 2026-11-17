package com.starveil.feature.player


/**
 * 一条排好轨道的弹幕。`atTimeMs` 永远是弹幕自己的时间，不会被排布算法改动 ——
 * 弹幕必须对上画面，任何"错峰/抖动"都是错的。
 */
internal data class LaidDanmu(
    val text: String,
    val atTimeMs: Long,
    val lane: Int,
    /** 弹幕自身颜色（`#RRGGBB` / `RRGGBB`）；null 用默认白。 */
    val colorHex: String? = null,
    /**
     * 文字宽度（像素），排布阶段量好存进来。
     *
     * 绘制层每帧都要判"还在不在屏内"，早先是逐条 `paint.measureText` —— 一屏几十条、
     * 60fps，每秒上千次文本测量，是绘制路径上最贵的操作。而排布本来就要量同一个字符串，
     * 存下来以后绘制只做加减。
     *
     * 默认 0 是给单测直接构造 [LaidDanmu] 用的（那里不画，不需要真实宽度）。
     */
    val width: Float = 0f,
    /** 展示方式：0 滚动 / 1 顶部 / 2 底部，取值同 [DanmuItem.type]。 */
    val type: Int = DanmuItem.TYPE_SCROLL,
    /** 自己刚发、还没过审：绘制层据此弱化，取值同 [DanmuItem.pending]。 */
    val pending: Boolean = false,
)

/** 同轨两条弹幕之间额外留的空隙（像素）。 */
internal const val LANE_GAP_PX = 96f

/**
 * 单条滚动轨道同屏最多几条：6。
 *
 * 一条弹幕穿屏约 3.6 秒（见 [TRAVEL_SECONDS]），6 条摊平约合每 0.6 秒才允许一条进同一条
 * 轨道；再叠上"上一条尾巴进屏"那道闸门，实际密度比这个还松一点。
 *
 * 为什么要有这一条：只有尾巴进屏这道闸时，一条轨道理论上能无限堆——整集三千条弹幕
 * 会把画面糊成一层移动的字墙，什么都读不出来。超了直接丢，与"轨道全满就丢"同一口径；
 * 不能延后，延后等于这条弹幕对不上画面。
 */
internal const val MAX_ON_SCREEN_PER_LANE = 6

/**
 * 顶部 / 底部弹幕的停留时长（毫秒）：4 秒。
 *
 * 滚动一条穿屏 3.6 秒，固定弹幕要留够读完的时间，取 4 秒；再长就与画面脱节，
 * 观众看到的内容和弹幕说的那一刻对不上。
 */
internal const val FIXED_DWELL_MS = 4_000L

/**
 * 顶部 / 底部各自最多几条槽：与滚动轨道下限 [MIN_LANES] 同值（1 条）。
 *
 * 固定弹幕是"停在画面上"的，一条就足够醒目；多占槽会把滚动区域从上下两头压扁，
 * 而滚动才是弹幕的主体。
 */
internal const val FIXED_SLOT_COUNT = MIN_LANES

/**
 * 一次横穿屏幕的毫秒数，与绘制层的 [TRAVEL_SECONDS] 是同一个量。
 *
 * 排布只需要知道"这条什么时候飘出左边缘"来回收屏内计数；横向速度本来就是按
 * 「整屏 / [TRAVEL_SECONDS]」定的，所以穿屏时长与屏宽无关，是个常数。
 */
private val SCREEN_TRAVEL_MS = (TRAVEL_SECONDS * 1_000f).toLong()

/**
 * 排布参数：轨道数、速度、间距、文字宽度测量。收成对象是为了让 [layoutDanmu] 参数不超 5 个。
 */
internal class DanmuLayoutConfig(
    val laneCount: Int,
    val speedPxPerSec: Float,
    val gapPx: Float,
    val measureWidth: (String) -> Float,
) {
    val valid: Boolean get() = laneCount > 0 && speedPxPerSec > 0f
}

/** 未知的展示方式一律按滚动画：宁可多一条滚动的，也不要整条弹幕凭空消失。 */
private val DanmuItem.isScrolling: Boolean
    get() = type != DanmuItem.TYPE_TOP && type != DanmuItem.TYPE_BOTTOM

/**
 * 一张轨道占用表：`freeAtMs`（下一条最早可入场）与 `onScreen`（屏内条数）两条平行数组。
 *
 * 两个数回答的是不同的问题：`freeAtMs` 管"会不会追尾"，一条轨道只要上一条尾巴进屏就
 * 放开下一条；`onScreen` 管"这一行会不会变成字墙"（见 [MAX_ON_SCREEN_PER_LANE]）。
 *
 * 计数回收不需要定时器：记住最后一次入场的弹幕何时飘出左边缘（`exitAtMs`），
 * 新弹幕来的时候比一下时间，过了就把计数清零。同一条轨道上的弹幕按时间入场、
 * 也按时间离场，所以"上一条的离场时间"就够用了，不必给每条弹幕留一个离场队列。
 */
private class LaneOccupancy(size: Int, private val maxOnScreen: Int) {
    private val freeAtMs = LongArray(size) { Long.MIN_VALUE }
    private val exitAtMs = LongArray(size) { Long.MIN_VALUE }
    private val onScreen = IntArray(size) { 0 }

    /**
     * 取一条此刻能用的轨道并立即占用；返回 -1 表示这条弹幕该丢。
     *
     * [holdMs] 是它占用轨道多久（下一条最早可入场），[exitAfterMs] 是它多久后离场。
     * 滚动弹幕这两个数不同（尾巴进屏 ≠ 整条离场），固定弹幕两个都等于停留时长。
     */
    fun reserve(atTimeMs: Long, holdMs: Long, exitAfterMs: Long): Int {
        for (lane in freeAtMs.indices) {
            if (!accepts(lane, atTimeMs)) continue
            freeAtMs[lane] = atTimeMs + holdMs
            exitAtMs[lane] = atTimeMs + exitAfterMs
            onScreen[lane]++
            return lane
        }
        return -1
    }

    /**
     * 这条轨道此刻能不能放：既不追尾，也没到同屏上限。
     *
     * 屏内计数按"最后一条的离场时间"回收——只要求计数不持续失真，
     * 不追求逐帧精确，否则就得上定时器，而排布是纯函数，不该有副作用时序。
     */
    private fun accepts(lane: Int, atTimeMs: Long): Boolean {
        if (freeAtMs[lane] > atTimeMs) return false
        if (atTimeMs >= exitAtMs[lane]) onScreen[lane] = 0
        return onScreen[lane] < maxOnScreen
    }
}

/**
 * 弹幕排布（纯函数，可单测）。
 *
 * 规则与主流播放器一致：
 * 1. 按时间升序处理，**入场时间不修改**；
 * 2. 一条滚动弹幕占用某轨道直到"它的尾巴完全进入屏幕"为止，即
 *    `freeAt = start + (textWidth + gap) / speed`；这保证了同轨不会追尾（长弹幕更久），
 *    另加同屏条数上限（[MAX_ON_SCREEN_PER_LANE]）压住密度；
 * 3. 顶部 / 底部固定弹幕不参与滚动轨道，各自走一条独立的槽位表（[FIXED_SLOT_COUNT] 条），
 *    停留 [FIXED_DWELL_MS]；
 * 4. 轨道 / 槽位都满时**丢弃这条**，而不是延后（延后＝对不上画面）或硬挤（＝叠字）。
 *
 * 之所以按整集一次算好而不是按 10 秒窗口算：窗口边界会把轨道状态清零，
 * 结果就是每个窗口开头都叠一批。
 */
internal fun layoutDanmu(items: List<DanmuItem>, config: DanmuLayoutConfig): List<LaidDanmu> {
    if (items.isEmpty() || !config.valid) return emptyList()
    val scrollLanes = LaneOccupancy(config.laneCount, MAX_ON_SCREEN_PER_LANE)
    val topSlots = LaneOccupancy(FIXED_SLOT_COUNT, FIXED_SLOT_COUNT)
    val bottomSlots = LaneOccupancy(FIXED_SLOT_COUNT, FIXED_SLOT_COUNT)
    val out = ArrayList<LaidDanmu>(items.size)
    // 两轮：先本站用户弹幕（priority 0）占轨，再让官方弹幕填剩下的空位。
    // 不能合成一轮按时间排——官方弹幕十秒能有几十条，会把用户弹幕全挤掉。
    items.groupBy { it.priority }.toSortedMap().forEach { (_, group) ->
        out += placeScrolling(group.sortedBy { it.atTimeMs }, scrollLanes, config)
    }
    // 固定弹幕只有一两条槽，必须按时间先后统一排：分组会让"用户 100 秒那条"提前占住槽位，
    // 把官方 0~99 秒的固定弹幕全挡掉。同一时刻并列时用户弹幕在前。
    val fixedOrder = items.sortedWith(compareBy({ it.atTimeMs }, { it.priority }))
    out += placeFixed(fixedOrder, topSlots, config, DanmuItem.TYPE_TOP)
    out += placeFixed(fixedOrder, bottomSlots, config, DanmuItem.TYPE_BOTTOM)
    // 输出按时间排序：绘制层用二分取可见区间，必须有序
    return out.sortedBy { it.atTimeMs }
}

/** 排一组滚动弹幕；轨道占用按"上一条尾巴进屏"的时间累积，同轨同屏条数另有上限。 */
private fun placeScrolling(
    group: List<DanmuItem>,
    lanes: LaneOccupancy,
    config: DanmuLayoutConfig,
): List<LaidDanmu> {
    val out = ArrayList<LaidDanmu>(group.size)
    group.forEach { item ->
        if (item.text.isBlank() || !item.isScrolling) return@forEach
        val width = config.measureWidth(item.text)
        // 占用时长按真实文字宽度算：长弹幕占轨道更久，才不会追尾
        val tailMs = ((width + config.gapPx) / config.speedPxPerSec * 1_000f).toLong()
        // 离场时间＝整屏穿完 + 自身尾巴走完；gap 也多算进去了，方向偏保守（计数晚一点回收）
        val lane = lanes.reserve(
            atTimeMs = item.atTimeMs,
            holdMs = tailMs,
            exitAfterMs = SCREEN_TRAVEL_MS + tailMs,
        )
        if (lane < 0) return@forEach
        out += LaidDanmu(
            text = item.text,
            atTimeMs = item.atTimeMs,
            lane = lane,
            colorHex = item.colorHex,
            width = width,
            type = DanmuItem.TYPE_SCROLL,
            pending = item.pending,
        )
    }
    return out
}

/**
 * 排一组固定弹幕（顶部或底部）。
 *
 * 固定弹幕没有"进屏"过程：入场即整条出现，占槽时长就是停留时长；槽位释放靠时间比较，
 * 不需要定时器。同类型同一时刻超过槽位数就丢，与滚动轨道的口径一致。
 * `lane` 在这里是槽位号，绘制层按 [type] 决定从画面上沿还是下沿起算。
 */
private fun placeFixed(
    group: List<DanmuItem>,
    slots: LaneOccupancy,
    config: DanmuLayoutConfig,
    type: Int,
): List<LaidDanmu> {
    val out = ArrayList<LaidDanmu>(group.size)
    group.forEach { item ->
        if (item.text.isBlank() || item.type != type) return@forEach
        val slot = slots.reserve(
            atTimeMs = item.atTimeMs,
            holdMs = FIXED_DWELL_MS,
            exitAfterMs = FIXED_DWELL_MS,
        )
        if (slot < 0) return@forEach
        out += LaidDanmu(
            text = item.text,
            atTimeMs = item.atTimeMs,
            lane = slot,
            colorHex = item.colorHex,
            width = config.measureWidth(item.text),
            type = type,
            pending = item.pending,
        )
    }
    return out
}

/**
 * 某一帧的可绘制窗口 `[start, endExclusive)`。
 *
 * 与 [visibleRange] 是同一条规则（整集弹幕按时间升序，二分定位），区别只在结果写进
 * 字段：逐帧绘制路径每帧调一次，不能每次都造一个 IntRange 对象。
 */
internal class DanmuVisibleWindow {
    var start = 0
        private set
    var endExclusive = 0
        private set

    /** 本帧没有可绘制项。 */
    val isEmpty: Boolean get() = endExclusive <= start

    /**
     * 原地更新窗口；[travelMs] 是整条横穿屏的时间，用来把已离场的弹幕排掉。
     *
     * 固定弹幕的停留时间由绘制层按 [FIXED_DWELL_MS] 卡，这里只要求 [travelMs] 不小于它，
     * 否则固定弹幕会在最后一两百毫秒里被窗口提前剔掉（取法见 `DanmuLayer` 的场景构建）。
     */
    fun locate(items: List<LaidDanmu>, positionMs: Long, travelMs: Long) {
        if (items.isEmpty() || positionMs < 0) {
            start = 0
            endExclusive = 0
            return
        }
        val from = positionMs - travelMs
        var begin = items.binarySearchFirst { it.atTimeMs >= from }
        var finish = items.binarySearchFirst { it.atTimeMs > positionMs }
        if (begin < 0) begin = 0
        if (finish > items.size) finish = items.size
        start = begin
        endExclusive = finish
    }
}

/**
 * 找出某一帧应当绘制的弹幕区间下标。
 *
 * 整集弹幕是升序的，用二分定位窗口，避免每帧遍历几千条。
 */
internal fun visibleRange(items: List<LaidDanmu>, positionMs: Long, travelMs: Long): IntRange {
    val window = DanmuVisibleWindow().apply { locate(items, positionMs, travelMs) }
    return if (window.isEmpty) IntRange.EMPTY else window.start until window.endExclusive
}

/** 第一个满足条件的位置；找不到返回 size。 */
private inline fun List<LaidDanmu>.binarySearchFirst(predicate: (LaidDanmu) -> Boolean): Int {
    var low = 0
    var high = size
    while (low < high) {
        val mid = (low + high) ushr 1
        if (predicate(this[mid])) high = mid else low = mid + 1
    }
    return low
}

package com.starveil.feature.player

import android.graphics.Paint
import android.graphics.Typeface
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.MutableLongState
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.nativeCanvas
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.Constraints
import com.starveil.core.designsystem.starveilExtraColors
import com.starveil.core.designsystem.token.Spacing
import com.starveil.core.designsystem.token.parseArgbHexOrNull
import kotlin.math.abs

/**
 * 横向速度：优酷 `getUniformSpeed()` 默认 0.275，单位是"屏宽/秒"
 * （`j.f1.a1.e.k.i.a` 反编译结果），即穿屏约 3.6 秒。
 */
private const val SPEED_SCREEN_PER_SECOND = 0.275f

/**
 * 一条弹幕横穿整屏的耗时（秒），由屏宽速度取倒数。
 *
 * [LaidDanmu] 的排布也读它：屏内条数上限要知道每条弹幕什么时候离场，
 * 而"离场"就是"穿完一屏 + 自己那条尾巴"，穿屏时长与屏宽无关，是个常数。
 */
internal const val TRAVEL_SECONDS = 1f / SPEED_SCREEN_PER_SECOND

/**
 * 行高与行间距：优酷 `lineHeight = 24 × density`、`lineSpace = lineHeight + 6 × density`，
 * y 直接取 `行号 × 行间距`，第 0 行就贴画面顶部。
 */
private val LINE_HEIGHT_DP = Spacing.danmuLineHeight

private val LINE_SPACE_DP = Spacing.danmuLineGap

/**
 * 同轨最小间隙（像素）：优酷用固定 40px 判断
 * （`b()` 里 `上一条右边缘 + 40.0f > 屏宽` 即换行），不按 dp 缩放。
 */
private const val LANE_EDGE_BUFFER_PX = 40f

/**
 * 待审弹幕的不透明度（百分比）：55。
 *
 * 自己刚发、还没过审的弹幕服务端只回给作者本人（`DanmuItem.pending`），
 * 用半透明把"别人还看不到"直接画出来；比弹一条提示好，不打断观看。
 */
private const val PENDING_ALPHA_PERCENT = 55

/**
 * 每轨速度系数（优酷 `uniformSpeed × random(0.85~1.15)` 的确定性版本）。
 *
 * 同轨复用同一系数，避免同轨内追尾；跨轨不同系数让同一时刻的多条弹幕自然错开。
 */
private val LANE_SPEED_FACTORS = floatArrayOf(1f, 0.88f, 1.12f, 0.94f, 1.06f, 0.85f)

private fun laneSpeedFactor(lane: Int): Float =
    LANE_SPEED_FACTORS[Math.floorMod(lane, LANE_SPEED_FACTORS.size)]

private const val NANOS_PER_MS = 1_000_000L

/** 播放位置与插值时钟漂移超过它重新锚定（拖进度、暂停后恢复）。 */
private const val RESYNC_THRESHOLD_MS = 400L

/** 行数硬上限。 */
internal const val DANMU_MAX_LANES = 6

/** 行数下限。顶部/底部固定弹幕的槽数也取这个值（见 `LaidDanmu` 的 FIXED_SLOT_COUNT）。 */
internal const val MIN_LANES = 1

/** 默认 3 行。 */
internal const val DANMU_DEFAULT_LANES = 3

/** 默认占画面上半部分。 */
internal const val DANMU_DEFAULT_AREA = 0.45f

/** 顶部起点：优酷第 0 行 y=0，弹幕直接贴画面顶部。 */
private val TOP_INSET_DP = Spacing.none

/** 绘制几何：行数、字号、区域比例、横向速度、顶部边距。 */
private class DanmuMotionGeometry(
    val lanes: Int,
    val textSizePx: Float,
    val speedPxPerSecond: Float,
    val window: DanmuLayoutWindow,
)

/** 可用区域：顶部让出控制栏，下方按用户选的显示区域折算。 */
private class DanmuLayoutWindow(
    val areaFraction: Float,
    val topInsetPx: Float,
    /** 行距（像素）：优酷 lineHeight 24dp + lineSpace 6dp。 */
    val laneStepPx: Float,
) {
    /**
     * 底部安全区（像素）：顶部内边距 + 一个行距。
     *
     * 底部弹幕不能贴着画布底边——控制条与手势区都压在那一块。用与顶部同一套几何推导，
     * 不写死像素：行距跟着字号与密度走，底部留白自动跟着变。
     */
    val bottomSafePx: Float get() = topInsetPx + laneStepPx
}

/** 一屏排布结果。 */
private class DanmuScene(
    val items: List<LaidDanmu>,
    val travelMs: Long,
    val motion: DanmuMotionGeometry,
)

/**
 * 一帧要画的东西：场景与颜色表在**组合期**定好，draw 阶段只改标量字段。
 *
 * 早先每帧 new 一层 `LaidFrame` + `DanmuFrameWindow` + `DanmuPalette`，由
 * [rememberInterpolatedPosition] 的 withFrameNanos 循环驱动，60fps 下每秒 180 次
 * 分配 + GC 抖动；现在帧间只有赋值，一个对象都不产生。
 */
private class DanmuDrawer(
    val scene: DanmuScene,
    val colorTable: Map<String, Int>,
    val fallbackColor: Int,
) {
    /** 当前帧的可绘制下标窗口：原地覆盖，不构造区间对象。 */
    val window = DanmuVisibleWindow()

    /**
     * 当前帧的播放位置与文字 alpha：每帧由 [drawDanmu] 写一次，[drawOne] 直接读。
     *
     * 收进这个持有者只为少一路穿参（`drawOne` 的参数个数会撞上 detekt 的
     * `LongParameterList`）。帧间仍然只是赋值，不产生对象。
     */
    var positionMs: Long = 0L
    var textAlpha: Int = 0
}

private class DanmuMetrics(
    val textSizePx: Float,
    val gapPx: Float,
)

private class DanmuSceneOptions(
    val laneCount: Int,
    val areaFraction: Float,
    val topInsetPx: Float,
    val laneStepPx: Float,
)

private class DanmuRenderSpec(
    val metrics: DanmuMetrics,
    val options: DanmuSceneOptions,
)

/**
 * 自绘弹幕层。
 *
 * - [layoutDanmu] 决定哪条弹幕进哪条轨道（按真实文字宽度算占用时长），
 *   顶部/底部固定弹幕另走槽位表，不挤滚动轨道；
 * - 本层按播放位置算横坐标（滚动）或水平居中（顶部/底部）、按用户选的行数分行、
 *   每条用各自颜色画；待审弹幕（`DanmuItem.pending`）画得更淡。
 *
 * 行数严格等于用户选择；行距在**绘制阶段**按真实画布高度算，避免起播第一帧
 * 约束未落定时算出错误行距（表现为"刚播少一行，拖进度后才正常"）。
 */
@Composable
fun DanmuLayer(
    items: List<DanmuItem>,
    modifier: Modifier = Modifier,
    isPlaying: Boolean = true,
    fontScale: Float = 1f,
    positionMs: Long = 0L,
    laneCount: Int = DANMU_DEFAULT_LANES,
    opacity: Float = 1f,
    areaFraction: Float = DANMU_DEFAULT_AREA,
) {
    if (items.isEmpty()) return
    val defaultColor = starveilExtraColors.danmuText.toArgb()
    val textStyle = MaterialTheme.typography.bodyMedium
    val density = LocalDensity.current
    val textSizePx = with(density) { textStyle.fontSize.toPx() } * fontScale
    val gapPx = LANE_EDGE_BUFFER_PX
    val laneStepPx = with(density) { (LINE_HEIGHT_DP + LINE_SPACE_DP).toPx() }
    val topInsetPx = with(density) { TOP_INSET_DP.toPx() }

    // 透明度单独记：drawDanmu 每条要设 paint.color（ARGB），会把 alpha 覆盖回 255
    val textAlpha = (opacity.coerceIn(0f, 1f) * 255).toInt()
    val paint = remember(defaultColor, textSizePx, textAlpha) {
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = defaultColor
            textSize = textSizePx
            typeface = Typeface.DEFAULT_BOLD
            alpha = textAlpha
        }
    }
    val colorTable = remember(items, defaultColor) { buildColorTable(items, defaultColor) }
    val framePosition = rememberInterpolatedPosition(positionMs = positionMs, isPlaying = isPlaying)

    BoxWithConstraints(modifier = modifier) {
        val scene = rememberDanmuScene(
            items = items,
            sizePx = constraints,
            paint = paint,
            spec = DanmuRenderSpec(
                metrics = DanmuMetrics(textSizePx = textSizePx, gapPx = gapPx),
                options = DanmuSceneOptions(
                    laneCount = laneCount,
                    areaFraction = areaFraction,
                    topInsetPx = topInsetPx,
                    laneStepPx = laneStepPx,
                ),
            ),
        )
        // 绘制器与场景一起缓存：只在尺寸 / 内容 / 颜色表变化时重建，帧间一个对象都不 new
        val drawer = remember(scene, colorTable) {
            DanmuDrawer(scene = scene, colorTable = colorTable, fallbackColor = defaultColor)
        }
        Canvas(modifier = Modifier.fillMaxSize()) {
            // 位置在绘制阶段读：每帧只重绘这一层，不触发重组
            drawDanmu(
                drawer = drawer,
                positionMs = framePosition.longValue,
                paint = paint,
                textAlpha = textAlpha,
            )
        }
    }
}

/** 与播放位置无关的排布：只在尺寸 / 字号 / 内容变化时重算。 */
@Composable
private fun rememberDanmuScene(
    items: List<DanmuItem>,
    sizePx: Constraints,
    paint: Paint,
    spec: DanmuRenderSpec,
): DanmuScene {
    val widthPx = sizePx.maxWidth.toFloat()
    val speedPxPerSecond = if (widthPx > 0f) widthPx / TRAVEL_SECONDS else 0f
    val lanes = spec.options.laneCount.coerceIn(MIN_LANES, DANMU_MAX_LANES)
    val motion = DanmuMotionGeometry(
        lanes = lanes,
        textSizePx = spec.metrics.textSizePx,
        speedPxPerSecond = speedPxPerSecond,
            window = DanmuLayoutWindow(
                areaFraction = spec.options.areaFraction,
                topInsetPx = spec.options.topInsetPx,
                laneStepPx = spec.options.laneStepPx,
            ),
    )
    return remember(items, widthPx, spec.metrics.textSizePx, spec.metrics.gapPx, lanes, speedPxPerSecond) {
        val laid = layoutDanmu(
            items = items,
            config = DanmuLayoutConfig(
                laneCount = lanes,
                speedPxPerSec = speedPxPerSecond,
                gapPx = spec.metrics.gapPx,
                measureWidth = { text -> paint.measureText(text) },
            ),
        )
        // 退出窗口要把整条文本走完算进去，否则长弹幕会在左边缘被提前移除。
        // 宽度用排布时量好的值：这里再 measureText 一遍就是白量（原来是每场景一次，
        // 逐帧那条路径已经不再测量了），也保证两处的宽度是同一个数。
        val widestText = laid.maxOfOrNull { it.width } ?: 0f
        val scrollMs = if (speedPxPerSecond > 0f) {
            ((widthPx + widestText) / speedPxPerSecond * 1_000f).toLong()
        } else {
            (TRAVEL_SECONDS * 1_000).toLong()
        }
        // 固定弹幕停留 4 秒，比滚动穿屏还长一点：窗口至少覆盖到停留结束，
        // 否则顶部/底部弹幕会在最后几十毫秒被二分窗口提前剔掉（表现为"闪一下就没"）
        val travelMs = maxOf(scrollMs, FIXED_DWELL_MS)
        DanmuScene(items = laid, travelMs = travelMs, motion = motion)
    }
}

/** 画一帧；下标窗口在复用容器里原地更新，帧间不分配对象。 */
private fun DrawScope.drawDanmu(
    drawer: DanmuDrawer,
    positionMs: Long,
    paint: Paint,
    textAlpha: Int,
) {
    val motion = drawer.scene.motion
    if (motion.speedPxPerSecond <= 0f) return
    // 当前帧的标量先写进持有者：单条绘制直接读，不再一路穿参
    drawer.positionMs = positionMs
    drawer.textAlpha = textAlpha
    drawer.window.locate(drawer.scene.items, positionMs, drawer.scene.travelMs)
    if (drawer.window.isEmpty) return
    val end = drawer.window.endExclusive
    var index = drawer.window.start
    while (index < end) {
        drawOne(drawer, index, paint)
        index++
    }
    // 还原，避免同一支 Paint 把上一条颜色带给下一条
    paint.color = drawer.fallbackColor
    paint.alpha = textAlpha
}

/** 单条：滚动算入场横坐标，顶部/底部居中；仍在屏内才画。 */
private fun DrawScope.drawOne(
    drawer: DanmuDrawer,
    index: Int,
    paint: Paint,
) {
    val item = drawer.scene.items[index]
    paint.color = item.colorHex?.let { drawer.colorTable[it] } ?: drawer.fallbackColor
    // 待审（自己刚发、别人还看不到）画淡：滚动与固定两种都必须弱化
    paint.alpha = if (item.pending) drawer.textAlpha * PENDING_ALPHA_PERCENT / 100 else drawer.textAlpha
    if (item.type == DanmuItem.TYPE_SCROLL) {
        drawScrolling(drawer, item, paint)
    } else {
        drawFixed(drawer, item, paint)
    }
}

/** 滚动弹幕：从右边缘进场、匀速飘出左边缘，只画还在屏内的那一段。 */
private fun DrawScope.drawScrolling(drawer: DanmuDrawer, item: LaidDanmu, paint: Paint) {
    val motion = drawer.scene.motion
    val age = drawer.positionMs - item.atTimeMs
    // 每轨速度带 ±15% 抖动（优酷 uniformSpeed × random(0.85~1.15)，同轨复用同一速度）：
    // 同一秒涌入的多条弹幕不会一直并排成"柱"，会自然错开
    val laneSpeed = motion.speedPxPerSecond * laneSpeedFactor(item.lane)
    val x = size.width - age / 1_000f * laneSpeed
    // 宽度直接用排布时量好的 [LaidDanmu.width]：绘制路径每帧不得再做文本测量
    if (x > size.width || x + item.width < 0f) return
    val baseline = motion.window.topInsetPx + motion.textSizePx + motion.window.laneStepPx * item.lane
    drawContext.canvas.nativeCanvas.drawText(item.text, x, baseline, paint)
}

/**
 * 顶部 / 底部弹幕：水平居中，垂直位置按槽位从顶部往下 / 从底部往上排。
 *
 * 停留时长在这里卡死（[FIXED_DWELL_MS]）：排布只负责"这一槽什么时候空出来"，
 * 真正的可见窗口由绘制判，到点直接消失。不做淡出——淡出每帧要改 alpha，收益不值。
 */
private fun DrawScope.drawFixed(drawer: DanmuDrawer, item: LaidDanmu, paint: Paint) {
    val motion = drawer.scene.motion
    val window = motion.window
    val age = drawer.positionMs - item.atTimeMs
    if (age < 0L || age > FIXED_DWELL_MS) return
    val x = (size.width - item.width) / 2f
    val baseline = if (item.type == DanmuItem.TYPE_BOTTOM) {
        size.height - window.bottomSafePx - window.laneStepPx * item.lane
    } else {
        // 顶部：第一条基线压在顶部内边距之下一个字号处，往下每条再加一个行距
        window.topInsetPx + motion.textSizePx + window.laneStepPx * item.lane
    }
    drawContext.canvas.nativeCanvas.drawText(item.text, x, baseline, paint)
}

/** 颜色表：带不带井号都认，解析失败回落默认白（解析规则见 token 层的 parseArgbHexOrNull）。 */
private fun buildColorTable(items: List<DanmuItem>, defaultColor: Int): Map<String, Int> {
    val table = HashMap<String, Int>()
    items.forEach { item ->
        val hex = item.colorHex?.trim().orEmpty()
        if (hex.isEmpty() || hex in table) return@forEach
        table[hex] = parseArgbHexOrNull(hex) ?: defaultColor
    }
    return table
}

/**
 * 播放位置的逐帧插值。
 *
 * 返回可变状态，由绘制层在 draw 阶段读取：每帧只重绘弹幕层，不重组。
 */
@Composable
private fun rememberInterpolatedPosition(positionMs: Long, isPlaying: Boolean): MutableLongState {
    val framePosition = remember { mutableLongStateOf(positionMs) }
    val anchorPosition = remember { mutableLongStateOf(positionMs) }
    val anchorNanos = remember { mutableLongStateOf(0L) }
    LaunchedEffect(positionMs) {
        if (abs(positionMs - framePosition.longValue) > RESYNC_THRESHOLD_MS) {
            anchorPosition.longValue = positionMs
            framePosition.longValue = positionMs
            anchorNanos.longValue = 0L
        }
    }
    LaunchedEffect(isPlaying) {
        if (!isPlaying) return@LaunchedEffect
        if (anchorNanos.longValue == 0L) anchorPosition.longValue = positionMs
        val startNs = withFrameNanos { it }
        if (anchorNanos.longValue == 0L) anchorNanos.longValue = startNs
        val basePosition = anchorPosition.longValue
        val baseNanos = anchorNanos.longValue
        while (true) {
            withFrameNanos { now ->
                framePosition.longValue = basePosition + (now - baseNanos) / NANOS_PER_MS
            }
        }
    }
    return framePosition
}

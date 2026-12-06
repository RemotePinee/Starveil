import CoreModel
import Foundation

/// 弹幕规格常量（与安卓端 `DanmuLayer.kt` / `LaidDanmu.kt` / `DanmuComposerPanel.kt` 1:1 对齐）。
public enum DanmuSpec {
    public static let speedScreenPerSecond: Double = 0.275
    public static let travelSeconds: Double = 1.0 / speedScreenPerSecond
    public static let lineHeight: CGFloat = 24
    public static let lineGap: CGFloat = 6
    public static let laneStep: CGFloat = lineHeight + lineGap
    public static let laneEdgeBuffer: CGFloat = 40
    public static let maxOnScreenPerLane = 6
    public static let fixedDwellSeconds: Double = 4.0
    public static let fixedSlotCount = 1
    public static let pendingAlphaRatio: Double = 0.55
    public static let defaultFontScale: Double = 1.0
    public static let smallFontScale: Double = 0.85
    public static let defaultLanes = 3
    public static let minLanes = 1
    public static let maxLanes = 6
    public static let laneSteps = [2, 3, 4, 6]
    public static let defaultAreaFraction: CGFloat = 0.45
    public static let opacitySteps: [Double] = [1.0, 0.8, 0.6]
    public static let baseFontSize: CGFloat = 14
    public static let laneSpeedFactors: [Double] = [1.0, 0.88, 1.12, 0.94, 1.06, 0.85]

    public static let hexSwatches: [String] = [
        "#FFFFFF", "#FF4159", "#FF8A00", "#FFD700", "#39D98A",
        "#25CEE8", "#4A9BFF", "#9B6BFF", "#FF6FA8", "#C9CBD3"
    ]

    public static func laneSpeedFactor(for lane: Int) -> Double {
        let count = laneSpeedFactors.count
        return laneSpeedFactors[((lane % count) + count) % count]
    }
}

/// 本地持久化弹幕显示偏好（字段与联动规则 1:1 对齐安卓端 `DanmuPrefs`）。
@MainActor
public final class DanmuPreferences: ObservableObject {
    @Published public var colorIndex: Int { didSet { persist() } }
    @Published public var fontScale: Double { didSet { persist() } }
    @Published public private(set) var laneCount: Int { didSet { persist() } }
    @Published public private(set) var areaFull: Bool { didSet { persist() } }
    @Published public var opacity: Double { didSet { persist() } }

    private let defaults: UserDefaults

    public init(defaults: UserDefaults = .standard) {
        self.defaults = defaults
        let savedColor = defaults.object(forKey: Keys.colorIndex) as? Int ?? 0
        self.colorIndex = DanmuSpec.hexSwatches.indices.contains(savedColor) ? savedColor : 0
        let savedFont = defaults.object(forKey: Keys.fontScale) as? Double ?? DanmuSpec.defaultFontScale
        self.fontScale = savedFont > 0 ? savedFont : DanmuSpec.defaultFontScale
        let savedLanes = defaults.object(forKey: Keys.laneCount) as? Int ?? DanmuSpec.defaultLanes
        self.laneCount = min(DanmuSpec.maxLanes, max(DanmuSpec.minLanes, savedLanes))
        self.areaFull = defaults.object(forKey: Keys.areaFull) as? Bool ?? false
        let savedOpacity = defaults.object(forKey: Keys.opacity) as? Double ?? 1.0
        self.opacity = min(1.0, max(0.2, savedOpacity))
    }

    public var areaFraction: CGFloat { areaFull ? 1.0 : DanmuSpec.defaultAreaFraction }

    public var activeColorHex: String {
        DanmuSpec.hexSwatches.indices.contains(colorIndex) ? DanmuSpec.hexSwatches[colorIndex] : "#FFFFFF"
    }

    /// 选 4 / 6 行时自动联动切为全屏（与安卓 `DanmuPrefs.selectLaneCount` 一致）。
    public func selectLaneCount(_ lanes: Int) {
        laneCount = min(DanmuSpec.maxLanes, max(DanmuSpec.minLanes, lanes))
        if laneCount > DanmuSpec.defaultLanes { areaFull = true }
    }

    /// 只切区域不动已选行数，由绘制层按真实区域高度裁剪。
    public func selectArea(full: Bool) {
        areaFull = full
    }

    private func persist() {
        defaults.set(colorIndex, forKey: Keys.colorIndex)
        defaults.set(fontScale, forKey: Keys.fontScale)
        defaults.set(laneCount, forKey: Keys.laneCount)
        defaults.set(areaFull, forKey: Keys.areaFull)
        defaults.set(opacity, forKey: Keys.opacity)
    }

    private enum Keys {
        static let colorIndex = "starveil.danmu.colorIndex"
        static let fontScale = "starveil.danmu.fontScale"
        static let laneCount = "starveil.danmu.laneCount"
        static let areaFull = "starveil.danmu.areaFull"
        static let opacity = "starveil.danmu.opacity"
    }
}

/// 排好轨道的弹幕条目（不可变，时间轴永不偏移）。
struct LaidDanmu: Sendable {
    let text: String
    let timeSeconds: Double
    let lane: Int
    let colorHex: String
    let width: CGFloat
    let type: Int
    let pending: Bool
}

/// 轨道排布引擎（纯函数，1:1 复刻安卓 `LaidDanmu.kt`：防追尾、单轨同屏上限 6、顶/底固定 1 槽停留 4s、用户优先）。
enum DanmuLayoutEngine {
    static func layout(
        items: [DanmuItem],
        laneCount: Int,
        speedPxPerSec: Double,
        measureWidth: (String) -> CGFloat
    ) -> [LaidDanmu] {
        guard !items.isEmpty, laneCount > 0, speedPxPerSec > 0 else { return [] }
        var scrollLanes = LaneOccupancy(size: laneCount, maxOnScreen: DanmuSpec.maxOnScreenPerLane)
        var topSlots = LaneOccupancy(size: DanmuSpec.fixedSlotCount, maxOnScreen: DanmuSpec.fixedSlotCount)
        var bottomSlots = LaneOccupancy(size: DanmuSpec.fixedSlotCount, maxOnScreen: DanmuSpec.fixedSlotCount)
        var result: [LaidDanmu] = []
        result.reserveCapacity(items.count)

        let grouped = Dictionary(grouping: items, by: \.priority)
        for priority in grouped.keys.sorted() {
            let sorted = (grouped[priority] ?? []).sorted { $0.timeSeconds < $1.timeSeconds }
            placeScrolling(sorted, lanes: &scrollLanes, speed: speedPxPerSec, measure: measureWidth, out: &result)
        }

        let fixedOrder = items.sorted {
            if $0.timeSeconds != $1.timeSeconds { return $0.timeSeconds < $1.timeSeconds }
            return $0.priority < $1.priority
        }
        placeFixed(fixedOrder, type: DanmuItem.typeTop, slots: &topSlots, measure: measureWidth, out: &result)
        placeFixed(fixedOrder, type: DanmuItem.typeBottom, slots: &bottomSlots, measure: measureWidth, out: &result)

        return result.sorted { $0.timeSeconds < $1.timeSeconds }
    }

    static func visibleRange(in items: [LaidDanmu], at nowSec: Double, travelSec: Double) -> Range<Int> {
        guard !items.isEmpty, nowSec >= 0 else { return 0..<0 }
        let from = nowSec - travelSec
        let start = lowerBound(in: items) { $0.timeSeconds >= from }
        let end = lowerBound(in: items) { $0.timeSeconds > nowSec }
        return start..<max(start, end)
    }

    private static func placeScrolling(
        _ items: [DanmuItem],
        lanes: inout LaneOccupancy,
        speed: Double,
        measure: (String) -> CGFloat,
        out: inout [LaidDanmu]
    ) {
        for item in items {
            let trimmed = item.text.trimmingCharacters(in: .whitespacesAndNewlines)
            guard !trimmed.isEmpty,
                  item.type != DanmuItem.typeTop,
                  item.type != DanmuItem.typeBottom else { continue }
            let width = measure(trimmed)
            let tailSec = Double(width + DanmuSpec.laneEdgeBuffer) / speed
            let lane = lanes.reserve(
                at: item.timeSeconds,
                hold: tailSec,
                exitAfter: DanmuSpec.travelSeconds + tailSec
            )
            guard lane >= 0 else { continue }
            out.append(LaidDanmu(
                text: trimmed,
                timeSeconds: item.timeSeconds,
                lane: lane,
                colorHex: item.colorHex,
                width: width,
                type: DanmuItem.typeScroll,
                pending: item.pending
            ))
        }
    }

    private static func placeFixed(
        _ items: [DanmuItem],
        type: Int,
        slots: inout LaneOccupancy,
        measure: (String) -> CGFloat,
        out: inout [LaidDanmu]
    ) {
        for item in items {
            let trimmed = item.text.trimmingCharacters(in: .whitespacesAndNewlines)
            guard !trimmed.isEmpty, item.type == type else { continue }
            let slot = slots.reserve(
                at: item.timeSeconds,
                hold: DanmuSpec.fixedDwellSeconds,
                exitAfter: DanmuSpec.fixedDwellSeconds
            )
            guard slot >= 0 else { continue }
            out.append(LaidDanmu(
                text: trimmed,
                timeSeconds: item.timeSeconds,
                lane: slot,
                colorHex: item.colorHex,
                width: measure(trimmed),
                type: type,
                pending: item.pending
            ))
        }
    }

    private static func lowerBound(in items: [LaidDanmu], predicate: (LaidDanmu) -> Bool) -> Int {
        var low = 0
        var high = items.count
        while low < high {
            let mid = (low + high) >> 1
            if predicate(items[mid]) { high = mid } else { low = mid + 1 }
        }
        return low
    }
}

private struct LaneOccupancy {
    private var freeAt: [Double]
    private var exitAt: [Double]
    private var onScreen: [Int]
    private let maxOnScreen: Int

    init(size: Int, maxOnScreen: Int) {
        self.freeAt = Array(repeating: -.greatestFiniteMagnitude, count: size)
        self.exitAt = Array(repeating: -.greatestFiniteMagnitude, count: size)
        self.onScreen = Array(repeating: 0, count: size)
        self.maxOnScreen = maxOnScreen
    }

    mutating func reserve(at timeSec: Double, hold: Double, exitAfter: Double) -> Int {
        for lane in freeAt.indices {
            guard freeAt[lane] <= timeSec else { continue }
            if timeSec >= exitAt[lane] { onScreen[lane] = 0 }
            guard onScreen[lane] < maxOnScreen else { continue }
            freeAt[lane] = timeSec + hold
            exitAt[lane] = timeSec + exitAfter
            onScreen[lane] += 1
            return lane
        }
        return -1
    }
}

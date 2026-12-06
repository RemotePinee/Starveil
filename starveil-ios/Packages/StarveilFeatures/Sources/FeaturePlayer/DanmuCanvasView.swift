import CoreDesignSystem
import CoreModel
import SwiftUI

/// 单条弹幕渲染模型（保留原有公开 API 供单测与外部使用）。
public struct DanmuRenderItem: Identifiable, Sendable {
    public let id: String
    public let text: String
    public let colorIndex: Int
    public let normalizedY: CGFloat
    public let progress: CGFloat

    public init(id: String, text: String, colorIndex: Int, normalizedY: CGFloat, progress: CGFloat) {
        self.id = id
        self.text = text
        self.colorIndex = colorIndex
        self.normalizedY = normalizedY
        self.progress = progress
    }
}

/// 弹幕渲染显示配置快照（对齐安卓端 `DanmuLayer`：字号档、行数、显示区域、不透明度）。
public struct DanmuDisplayConfig: Equatable, Sendable {
    public let fontScale: Double
    public let laneCount: Int
    public let areaFraction: CGFloat
    public let opacity: Double

    public init(
        fontScale: Double = DanmuSpec.defaultFontScale,
        laneCount: Int = DanmuSpec.defaultLanes,
        areaFraction: CGFloat = DanmuSpec.defaultAreaFraction,
        opacity: Double = 1.0
    ) {
        self.fontScale = fontScale
        self.laneCount = laneCount
        self.areaFraction = areaFraction
        self.opacity = opacity
    }
}

/// 60fps 自绘弹幕层（1:1 对齐安卓 `DanmuLayer.kt`：0.275 屏/秒、每轨独立防追尾速度系数、顶部/底部 4s 固定槽、待审 55% 淡显、二分窗口）。
public struct DanmuCanvasView: View {
    @Environment(\.starveilTheme) private var theme
    private let items: [DanmuItem]
    private let enabled: Bool
    private let isPlaying: Bool
    private let baseSeconds: Double
    private let tickDate: Date
    private let playbackSpeed: Double
    private let displayConfig: DanmuDisplayConfig

    public init(items: [DanmuRenderItem]) {
        self.items = items.enumerated().map { idx, item in
            DanmuItem(id: idx, timeSeconds: 0, type: 0, colorHex: "#FFFFFF", text: item.text)
        }
        self.enabled = !items.isEmpty
        self.isPlaying = false
        self.baseSeconds = 0
        self.tickDate = Date()
        self.playbackSpeed = 1.0
        self.displayConfig = DanmuDisplayConfig()
    }

    public init(
        items: [DanmuItem],
        enabled: Bool,
        isPlaying: Bool,
        baseSeconds: Double,
        tickDate: Date,
        playbackSpeed: Double = 1.0,
        displayConfig: DanmuDisplayConfig = DanmuDisplayConfig()
    ) {
        self.items = items
        self.enabled = enabled
        self.isPlaying = isPlaying
        self.baseSeconds = baseSeconds
        self.tickDate = tickDate
        self.playbackSpeed = playbackSpeed
        self.displayConfig = displayConfig
    }

    public var body: some View {
        if enabled && !items.isEmpty {
            GeometryReader { proxy in
                DanmuTimelineStage(
                    items: items,
                    canvasSize: proxy.size,
                    isPlaying: isPlaying,
                    baseSeconds: baseSeconds,
                    tickDate: tickDate,
                    playbackSpeed: playbackSpeed,
                    displayConfig: displayConfig,
                    defaultColor: theme.danmuText,
                    shadowColor: theme.onImageSurface.opacity(0.85)
                )
            }
            .allowsHitTesting(false)
        }
    }
}

private struct DanmuTimelineStage: View {
    let items: [DanmuItem]
    let canvasSize: CGSize
    let isPlaying: Bool
    let baseSeconds: Double
    let tickDate: Date
    let playbackSpeed: Double
    let displayConfig: DanmuDisplayConfig
    let defaultColor: Color
    let shadowColor: Color

    @State private var laidItems: [LaidDanmu] = []
    @State private var travelWindowSeconds: Double = DanmuSpec.fixedDwellSeconds

    private var layoutKey: String {
        let width = Int(canvasSize.width.rounded())
        let height = Int(canvasSize.height.rounded())
        let scale = Int((displayConfig.fontScale * 100).rounded())
        let area = Int((displayConfig.areaFraction * 100).rounded())
        let lastId = items.last?.id ?? 0
        return "\(items.count)-\(lastId)-\(width)x\(height)-\(scale)-\(displayConfig.laneCount)-\(area)"
    }

    var body: some View {
        TimelineView(.animation(minimumInterval: 1.0 / 60.0, paused: !isPlaying)) { timeline in
            let elapsed = isPlaying ? max(0, timeline.date.timeIntervalSince(tickDate)) * playbackSpeed : 0
            let nowSec = baseSeconds + elapsed
            Canvas { context, size in
                drawFrame(at: nowSec, in: &context, size: size)
            }
        }
        .onAppear { rebuildLayout() }
        .onChange(of: layoutKey) { _ in rebuildLayout() }
    }

    private func rebuildLayout() {
        let width = Double(canvasSize.width)
        guard width > 0 else {
            laidItems = []
            return
        }
        let speed = width / DanmuSpec.travelSeconds
        let fontSize = DanmuSpec.baseFontSize * CGFloat(displayConfig.fontScale)
        let usableHeight = max(DanmuSpec.laneStep, canvasSize.height * displayConfig.areaFraction)
        let maxFittable = max(DanmuSpec.minLanes, Int(usableHeight / DanmuSpec.laneStep))
        let effectiveLanes = min(displayConfig.laneCount, maxFittable)

        let laid = DanmuLayoutEngine.layout(
            items: items,
            laneCount: effectiveLanes,
            speedPxPerSec: speed,
            measureWidth: { estimateWidth(for: $0, fontSize: fontSize) }
        )
        let widest = Double(laid.map(\.width).max() ?? 0)
        let slowestFactor = DanmuSpec.laneSpeedFactors.min() ?? 0.85
        let scrollWindow = (width + widest) / (speed * slowestFactor)
        laidItems = laid
        travelWindowSeconds = max(scrollWindow, DanmuSpec.fixedDwellSeconds)
    }

    private func drawFrame(at nowSec: Double, in context: inout GraphicsContext, size: CGSize) {
        let width = Double(size.width)
        guard width > 0, !laidItems.isEmpty else { return }
        let baseSpeed = width / DanmuSpec.travelSeconds
        let fontSize = DanmuSpec.baseFontSize * CGFloat(displayConfig.fontScale)
        let range = DanmuLayoutEngine.visibleRange(in: laidItems, at: nowSec, travelSec: travelWindowSeconds)
        guard !range.isEmpty else { return }

        let topInset: CGFloat = 10
        let bottomSafe = topInset + DanmuSpec.laneStep

        for idx in range {
            let item = laidItems[idx]
            let age = nowSec - item.timeSeconds
            guard age >= 0 else { continue }
            let alpha = item.pending ? displayConfig.opacity * DanmuSpec.pendingAlphaRatio : displayConfig.opacity
            let color = (ColorTokenParser.parseArgbHexOrNull(item.colorHex) ?? defaultColor).opacity(alpha)
            let resolved = context.resolve(
                Text(item.text)
                    .font(.system(size: fontSize, weight: .bold))
                    .foregroundColor(color)
            )
            if item.type == DanmuItem.typeScroll {
                let speed = baseSpeed * DanmuSpec.laneSpeedFactor(for: item.lane)
                let xPos = size.width - CGFloat(age * speed)
                guard xPos <= size.width, xPos + item.width >= 0 else { continue }
                let yPos = topInset + CGFloat(item.lane) * DanmuSpec.laneStep
                drawResolved(resolved, at: CGPoint(x: xPos, y: yPos), in: &context)
            } else if age <= DanmuSpec.fixedDwellSeconds {
                let xPos = (size.width - item.width) * 0.5
                let yPos = item.type == DanmuItem.typeBottom
                    ? size.height - bottomSafe - CGFloat(item.lane) * DanmuSpec.laneStep
                    : topInset + CGFloat(item.lane) * DanmuSpec.laneStep
                drawResolved(resolved, at: CGPoint(x: xPos, y: yPos), in: &context)
            }
        }
    }

    private func drawResolved(
        _ resolved: GraphicsContext.ResolvedText,
        at point: CGPoint,
        in context: inout GraphicsContext
    ) {
        context.drawLayer { layer in
            layer.addFilter(.shadow(color: shadowColor, radius: 1.5, x: 0, y: 1))
            layer.draw(resolved, at: point, anchor: .topLeading)
        }
    }

    private func estimateWidth(for text: String, fontSize: CGFloat) -> CGFloat {
        #if os(iOS)
        let font = UIFont.boldSystemFont(ofSize: fontSize)
        return (text as NSString).size(withAttributes: [.font: font]).width
        #else
        return CGFloat(text.count) * fontSize * 0.85
        #endif
    }
}

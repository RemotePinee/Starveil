import Combine
import Foundation
import SwiftUI
#if canImport(UIKit)
import UIKit
#endif

/// JellyGo `AmbientPalette` 1:1 复刻：提取海报四象限主色，平滑插值并驱动顶部 3×3 MeshGradient 氛围光。
public struct AmbientPalette: Equatable, Sendable {
    public var colors: [SIMD3<Double>]

    public static let neutral = AmbientPalette(colors: Array(repeating: SIMD3(0.10, 0.10, 0.12), count: 4))

    /// 默认深空月光靛蓝氛围色板（未加载到海报前的兜底色）。
    public static let brand = AmbientPalette(colors: [
        SIMD3(0.11, 0.14, 0.21), SIMD3(0.08, 0.10, 0.16),
        SIMD3(0.09, 0.12, 0.18), SIMD3(0.12, 0.15, 0.23)
    ])

    public init(colors: [SIMD3<Double>]) {
        self.colors = colors
    }

    public func mixed(with other: AmbientPalette, _ t: Double) -> AmbientPalette {
        AmbientPalette(colors: zip(colors, other.colors).map { $0 + ($1 - $0) * t })
    }
}

#if canImport(UIKit)
public extension UIImage {
    /// 8×8 下采样求四象限均色（饱和度限 0.48，亮度夹在 0.20~0.42，保证白色文字始终清晰）。
    nonisolated func extractAmbientPalette() -> AmbientPalette? {
        guard let cg = cgImage else { return nil }
        let side = 8
        var px = [UInt8](repeating: 0, count: side * side * 4)
        guard let ctx = CGContext(
            data: &px,
            width: side,
            height: side,
            bitsPerComponent: 8,
            bytesPerRow: side * 4,
            space: CGColorSpaceCreateDeviceRGB(),
            bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue
        ) else { return nil }
        ctx.interpolationQuality = .medium
        ctx.draw(cg, in: CGRect(x: 0, y: 0, width: side, height: side))

        let half = side / 2
        return AmbientPalette(colors: [
            Self.quadrant(px: px, side: side, xs: 0..<half, ys: 0..<half),
            Self.quadrant(px: px, side: side, xs: half..<side, ys: 0..<half),
            Self.quadrant(px: px, side: side, xs: 0..<half, ys: half..<side),
            Self.quadrant(px: px, side: side, xs: half..<side, ys: half..<side)
        ])
    }

    private nonisolated static func quadrant(
        px: [UInt8],
        side: Int,
        xs: Range<Int>,
        ys: Range<Int>
    ) -> SIMD3<Double> {
        var sum = SIMD3<Double>(0, 0, 0)
        var count = 0.0
        for y in ys {
            for x in xs {
                let idx = (y * side + x) * 4
                sum += SIMD3(Double(px[idx]), Double(px[idx + 1]), Double(px[idx + 2])) / 255.0
                count += 1
            }
        }
        return tuned(sum / max(count, 1))
    }

    private nonisolated static func tuned(_ c: SIMD3<Double>) -> SIMD3<Double> {
        var hue: CGFloat = 0
        var sat: CGFloat = 0
        var bri: CGFloat = 0
        var alpha: CGFloat = 0
        UIColor(red: c.x, green: c.y, blue: c.z, alpha: 1)
            .getHue(&hue, saturation: &sat, brightness: &bri, alpha: &alpha)
        if sat > 0.08 { sat = min(0.48, sat * 0.95) }
        bri = min(max(bri, 0.20), 0.42)
        var red: CGFloat = 0
        var green: CGFloat = 0
        var blue: CGFloat = 0
        UIColor(hue: hue, saturation: sat, brightness: bri, alpha: 1)
            .getRed(&red, green: &green, blue: &blue, alpha: &alpha)
        return SIMD3(Double(red), Double(green), Double(blue))
    }
}
#endif

/// 全局氛围光色板仓库：当前展示影片（首页 Hero / 详情页）推入自身海报色板。
@MainActor
public final class AmbientStore: ObservableObject {
    public static let shared = AmbientStore()

    @Published public private(set) var palette = AmbientPalette.brand
    @Published public private(set) var hasOverride = false
    public private(set) var openDetailCount = 0
    private var overrides: [(owner: UUID, palette: AmbientPalette)] = []

    public func detailDidAppear() { openDetailCount += 1 }
    public func detailDidDisappear() { openDetailCount = max(0, openDetailCount - 1) }

    public func push(_ palette: AmbientPalette, owner: UUID) {
        overrides.removeAll { $0.owner == owner }
        overrides.append((owner, palette))
        refresh()
    }

    public func pop(owner: UUID) {
        overrides.removeAll { $0.owner == owner }
        refresh()
    }

    private func refresh() {
        hasOverride = !overrides.isEmpty
        guard let latest = overrides.last?.palette else { return }
        if latest != palette { palette = latest }
    }
}

/// 全屏播放器覆盖页面时暂停背后氛围光 20fps 漂移，节省 GPU。
@MainActor
public final class BackgroundMotion: ObservableObject {
    public static let shared = BackgroundMotion()
    @Published public private(set) var isCovered = false
    private var coverCount = 0

    public func cover() {
        coverCount += 1
        isCovered = coverCount > 0
    }

    public func uncover() {
        coverCount = max(0, coverCount - 1)
        isCovered = coverCount > 0
    }
}

/// JellyGo `AmbientMeshBackground` 1:1 复刻：3×3 缓慢漂移 MeshGradient，顶部海报氛围色，底部溶进 #08070A。
public struct AmbientMeshBackground: View {
    let palette: AmbientPalette

    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @Environment(\.scenePhase) private var scenePhase
    @ObservedObject private var motion = BackgroundMotion.shared

    @State private var from = AmbientPalette.brand
    @State private var to = AmbientPalette.brand
    @State private var changedAt = Date.distantPast
    private let fadeDuration = 1.2

    public init(palette: AmbientPalette) {
        self.palette = palette
    }

    private var isStill: Bool {
        reduceMotion || scenePhase != .active || ProcessInfo.processInfo.isLowPowerModeEnabled || motion.isCovered
    }

    public var body: some View {
        TimelineView(.animation(minimumInterval: 1.0 / 20.0, paused: isStill)) { context in
            meshLayer(at: context.date)
        }
        .background(Palette.canvas)
        .onAppear {
            from = palette
            to = palette
        }
        .onChange(of: palette) { newValue in
            from = current(at: Date())
            to = newValue
            changedAt = Date()
        }
    }

    private func current(at date: Date) -> AmbientPalette {
        let ratio = min(max(date.timeIntervalSince(changedAt) / fadeDuration, 0), 1)
        let eased = ratio * ratio * (3 - 2 * ratio)
        return from.mixed(with: to, eased)
    }

    @ViewBuilder
    private func meshLayer(at date: Date) -> some View {
        let colors = current(at: date).colors
        if #available(iOS 18.0, macOS 15.0, *) {
            meshGradientView(colors: colors, date: date)
        } else {
            LinearGradient(
                colors: [
                    Color(red: colors[0].x, green: colors[0].y, blue: colors[0].z),
                    Color(red: colors[2].x * 0.55, green: colors[2].y * 0.55, blue: colors[2].z * 0.55),
                    Palette.canvas
                ],
                startPoint: .top,
                endPoint: .bottom
            )
        }
    }

    @available(iOS 18.0, macOS 15.0, *)
    private func meshGradientView(colors p: [SIMD3<Double>], date: Date) -> some View {
        let time = isStill ? 0 : date.timeIntervalSinceReferenceDate
        func wave(_ period: Double, _ phase: Double = 0) -> Float {
            Float(sin(time / period * 2 * .pi + phase))
        }
        func rgb(_ c: SIMD3<Double>, _ scale: Double = 1) -> Color {
            Color(red: c.x * scale, green: c.y * scale, blue: c.z * scale)
        }
        let topMid = (p[0] + p[1]) / 2
        let lowMid = (p[2] + p[3]) / 2

        return MeshGradient(
            width: 3,
            height: 3,
            points: [
                [0, 0], [0.5 + 0.16 * wave(11), 0], [1, 0],
                [0, 0.46 + 0.07 * wave(9, 1.3)],
                [0.5 + 0.14 * wave(13, 0.6), 0.42 + 0.09 * wave(7, 2.1)],
                [1, 0.50 + 0.08 * wave(10, 3.0)],
                [0, 1], [0.5, 1], [1, 1]
            ],
            colors: [
                rgb(p[0]), rgb(topMid, 0.9), rgb(p[1]),
                rgb(p[2], 0.55), rgb(lowMid, 0.7), rgb(p[3], 0.55),
                Palette.canvas, Palette.canvas, Palette.canvas
            ],
            smoothsColors: true
        )
    }
}

/// 随后端 `app_theme_ui` 皮肤联动的极光软光晕背景（搜索/筛选/直播/榜单/专题/我的）。
public struct BrandGlowBackground: View {
    @Environment(\.starveilTheme) private var theme
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @Environment(\.scenePhase) private var scenePhase
    @ObservedObject private var motion = BackgroundMotion.shared

    private struct GlowAnchor {
        let center: CGPoint
        let radius: CGSize
        let period: Double
        let phase: Double
    }

    private let anchors: [GlowAnchor] = [
        GlowAnchor(
            center: CGPoint(x: 0.25, y: 0.15),
            radius: CGSize(width: 0.62, height: 0.36),
            period: 19,
            phase: 0
        ),
        GlowAnchor(
            center: CGPoint(x: 0.85, y: 0.44),
            radius: CGSize(width: 0.56, height: 0.31),
            period: 23,
            phase: 2.4
        ),
        GlowAnchor(
            center: CGPoint(x: 0.38, y: 0.89),
            radius: CGSize(width: 0.66, height: 0.36),
            period: 27,
            phase: 4.1
        )
    ]

    public init() {}

    private var isStill: Bool {
        reduceMotion || scenePhase != .active || ProcessInfo.processInfo.isLowPowerModeEnabled || motion.isCovered
    }

    public var body: some View {
        let colors = theme.auroraColors
        TimelineView(.animation(minimumInterval: 1.0 / 20.0, paused: isStill)) { context in
            let time = isStill ? 0 : context.date.timeIntervalSinceReferenceDate
            Canvas { ctx, size in
                for (index, anchor) in anchors.enumerated() {
                    let color = colors.indices.contains(index) ? colors[index] : theme.primaryDeep
                    let wave = sin(time / anchor.period * 2 * .pi + anchor.phase)
                    let cx = (anchor.center.x + 0.07 * wave) * size.width
                    let cy = (anchor.center.y + 0.05 * wave) * size.height
                    var local = ctx
                    local.translateBy(x: cx, y: cy)
                    local.scaleBy(x: anchor.radius.width * size.width, y: anchor.radius.height * size.height)
                    local.fill(
                        Path(ellipseIn: CGRect(x: -1, y: -1, width: 2, height: 2)),
                        with: .radialGradient(
                            Gradient(stops: [
                                .init(color: color.opacity(0.85), location: 0),
                                .init(color: color.opacity(0.55), location: 0.45),
                                .init(color: color.opacity(0), location: 1)
                            ]),
                            center: .zero,
                            startRadius: 0,
                            endRadius: 1
                        )
                    )
                }
            }
        }
        .background(theme.background)
        .ignoresSafeArea()
    }
}

/// 挂在 NavigationStack 上的全局动态氛围背景（有海报采样时跟海报走，未加载前跟当前皮肤走）。
public struct AmbientBackdrop: View {
    @Environment(\.starveilTheme) private var theme
    @ObservedObject private var store = AmbientStore.shared
    public init() {}

    public var body: some View {
        AmbientMeshBackground(palette: store.hasOverride ? store.palette : theme.brandAmbientPalette)
            .ignoresSafeArea()
    }
}

public extension View {
    /// 影片页（首页/详情）挂载海报氛围光背景。
    @ViewBuilder
    func ambientPage() -> some View {
        #if os(iOS)
        if #available(iOS 18.0, *) {
            containerBackground(for: .navigation) { AmbientBackdrop() }
        } else {
            background(AmbientBackdrop())
        }
        #else
        background(AmbientBackdrop())
        #endif
    }

    /// 功能页（搜索/筛选/直播/榜单/我的）挂载品牌极光背景。
    @ViewBuilder
    func brandPage() -> some View {
        #if os(iOS)
        if #available(iOS 18.0, *) {
            containerBackground(for: .navigation) { BrandGlowBackground() }
        } else {
            background(BrandGlowBackground())
        }
        #else
        background(BrandGlowBackground())
        #endif
    }
}

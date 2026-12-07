import SwiftUI

/// JellyGo 风格圆形液态玻璃悬浮按钮（iOS 26 用 `.glassEffect(.clear.interactive(), in: .circle)`，低版本降级毛玻璃）。
public struct StarveilGlassCircleButton: View {
    @Environment(\.starveilTheme) private var theme
    private let systemName: String
    private let size: CGFloat
    private let tint: Color?
    private let action: () -> Void

    public init(
        systemName: String,
        size: CGFloat = 44,
        tint: Color? = nil,
        action: @escaping () -> Void
    ) {
        self.systemName = systemName
        self.size = size
        self.tint = tint
        self.action = action
    }

    public var body: some View {
        Button(action: action) {
            Image(systemName: systemName)
                .font(.system(size: size * 0.43, weight: .medium))
                .foregroundStyle(tint ?? theme.onImage)
                .frame(width: size, height: size)
                .contentShape(Circle())
                .starveilGlassCircle()
        }
        .buttonStyle(.plain)
    }
}

/// 精绘极简圆角漏斗筛选图标（与首页/短剧筛选入口共享同一几何规范）。
public struct StarveilFunnelShape: Shape {
    public init() {}

    public func path(in rect: CGRect) -> Path {
        let w = rect.width
        let h = rect.height
        var path = Path()
        path.move(to: CGPoint(x: w * 0.06, y: h * 0.12))
        path.addLine(to: CGPoint(x: w * 0.94, y: h * 0.12))
        path.addLine(to: CGPoint(x: w * 0.60, y: h * 0.54))
        path.addLine(to: CGPoint(x: w * 0.60, y: h * 0.88))
        path.addLine(to: CGPoint(x: w * 0.40, y: h * 0.78))
        path.addLine(to: CGPoint(x: w * 0.40, y: h * 0.54))
        path.closeSubpath()
        return path
    }
}

/// 圆形液态玻璃筛选按钮（默认 40×40，首页与短剧页统一复用）。
public struct StarveilFilterCircleButton: View {
    @Environment(\.starveilTheme) private var theme
    private let size: CGFloat
    private let action: () -> Void

    public init(size: CGFloat = 40, action: @escaping () -> Void) {
        self.size = size
        self.action = action
    }

    public var body: some View {
        Button(action: action) {
            StarveilFunnelShape()
                .stroke(
                    theme.onImage,
                    style: StrokeStyle(lineWidth: 1.75, lineCap: .round, lineJoin: .round)
                )
                .frame(width: size * 0.425, height: size * 0.4)
                .frame(width: size, height: size)
                .contentShape(Circle())
                .starveilGlassCircle()
        }
        .buttonStyle(.plain)
    }
}

/// JellyGo 风格主色渐变圆角图标徽章（严格对齐 SettingsView `iconBadge`）。
public struct StarveilIconBadge: View {
    @Environment(\.starveilTheme) private var theme
    private let systemName: String
    private let size: CGFloat
    private let muted: Bool

    public init(systemName: String, size: CGFloat = 32, muted: Bool = false) {
        self.systemName = systemName
        self.size = size
        self.muted = muted
    }

    public var body: some View {
        let shape = RoundedRectangle(cornerRadius: size * 0.3, style: .continuous)
        Image(systemName: systemName)
            .font(.system(size: size * 0.45, weight: .semibold))
            .foregroundStyle(theme.onPrimary)
            .frame(width: size, height: size)
            .background {
                if muted {
                    shape.fill(theme.chipBackground)
                } else {
                    shape.fill(theme.brandGradient)
                }
            }
    }
}

/// JellyGo 风格高对比白色药丸主按钮（`▶ 播放`，严格对齐 `bannerPlayLabel`）。
public struct StarveilCinemaCTAButton: View {
    @Environment(\.starveilTheme) private var theme
    private let title: String
    private let systemImage: String?
    private let horizontalPadding: CGFloat
    private let action: () -> Void

    public init(
        _ title: String,
        systemImage: String? = "play.fill",
        horizontalPadding: CGFloat = 52,
        action: @escaping () -> Void
    ) {
        self.title = title
        self.systemImage = systemImage
        self.horizontalPadding = horizontalPadding
        self.action = action
    }

    public var body: some View {
        Button(action: action) {
            HStack(spacing: DesignSpacingToken.xs) {
                if let systemImage {
                    Image(systemName: systemImage)
                        .font(.body.weight(.semibold))
                }
                Text(title)
                    .font(.body.weight(.semibold))
                    .lineLimit(1)
            }
            .foregroundStyle(theme.ctaForeground)
            .padding(.horizontal, horizontalPadding)
            .padding(.vertical, 14)
            .background(theme.ctaBackground, in: Capsule())
        }
        .buttonStyle(StarveilButtonPressStyle())
    }
}

public extension View {
    /// JellyGo `glassCard(cornerRadius:highlighted:bordered:)` 1:1 复刻。
    func starveilGlassCard(
        cornerRadius: CGFloat = 16,
        highlighted: Bool = false,
        bordered: Bool = true
    ) -> some View {
        modifier(JellyGlassCardModifier(cornerRadius: cornerRadius, highlighted: highlighted, bordered: bordered))
    }

    /// 圆形液态玻璃（iOS 26 原生 `.glassEffect`）。
    @ViewBuilder
    func starveilGlassCircle(clear: Bool = false) -> some View {
        #if os(iOS)
        if #available(iOS 26.0, *) {
            self.glassEffect(clear ? .clear.interactive() : .regular.interactive(), in: .circle)
        } else {
            self.background(.ultraThinMaterial, in: Circle())
        }
        #else
        self.background(.ultraThinMaterial, in: Circle())
        #endif
    }

    /// 胶囊液态玻璃（iOS 26 原生 `.glassEffect`）。
    @ViewBuilder
    func starveilGlassCapsule(clear: Bool = false) -> some View {
        #if os(iOS)
        if #available(iOS 26.0, *) {
            self.glassEffect(clear ? .clear : .regular.interactive(), in: .capsule)
        } else {
            self.background(.ultraThinMaterial, in: Capsule())
        }
        #else
        self.background(.ultraThinMaterial, in: Capsule())
        #endif
    }

    /// 圆角矩形液态玻璃面板（iOS 26 原生 `.glassEffect`，用于悬浮菜单与弹出卡片）。
    @ViewBuilder
    func starveilLiquidGlassRect(cornerRadius: CGFloat = 22, clear: Bool = false) -> some View {
        let shape = RoundedRectangle(cornerRadius: cornerRadius, style: .continuous)
        #if os(iOS)
        if #available(iOS 26.0, *) {
            self.glassEffect(clear ? .clear.interactive() : .regular.interactive(), in: shape)
        } else {
            self.background(.ultraThinMaterial, in: shape)
        }
        #else
        self.background(.ultraThinMaterial, in: shape)
        #endif
    }

    /// 原生 iOS 26 液态玻璃表面（支持可选着色与交互高光，低版本自动降级为磨砂材质）。
    @ViewBuilder
    func starveilLiquidGlassSurface(
        cornerRadius: CGFloat = 24,
        tint: Color? = nil,
        interactive: Bool = false
    ) -> some View {
        let shape = RoundedRectangle(cornerRadius: cornerRadius, style: .continuous)
        #if os(iOS)
        if #available(iOS 26.0, *) {
            if let tint {
                self.glassEffect(interactive ? .regular.tint(tint).interactive() : .regular.tint(tint), in: shape)
            } else {
                self.glassEffect(interactive ? .regular.interactive() : .regular, in: shape)
            }
        } else {
            self.background(.ultraThinMaterial, in: shape)
                .background(tint ?? Color.clear, in: shape)
        }
        #else
        self.background(.ultraThinMaterial, in: shape)
            .background(tint ?? Color.clear, in: shape)
        #endif
    }

    /// 原生 iOS 26 液态玻璃胶囊（支持可选着色与交互高光）。
    @ViewBuilder
    func starveilLiquidGlassCapsule(tint: Color? = nil, interactive: Bool = true) -> some View {
        #if os(iOS)
        if #available(iOS 26.0, *) {
            if let tint {
                self.glassEffect(interactive ? .regular.tint(tint).interactive() : .regular.tint(tint), in: .capsule)
            } else {
                self.glassEffect(interactive ? .regular.interactive() : .regular, in: .capsule)
            }
        } else {
            self.background(.ultraThinMaterial, in: Capsule())
                .background(tint ?? Color.clear, in: Capsule())
        }
        #else
        self.background(.ultraThinMaterial, in: Capsule())
            .background(tint ?? Color.clear, in: Capsule())
        #endif
    }

    /// 影院深色熏黑液态玻璃面板（压在明亮视频画面上仍保持高对比度清晰可读，同时保留 iOS 26 液态玻璃折射边光）。
    func starveilSmokedLiquidGlassRect(cornerRadius: CGFloat = 24) -> some View {
        modifier(SmokedLiquidGlassRectModifier(cornerRadius: cornerRadius))
    }

    /// iOS 26 顶部滚动边缘渐隐关闭，防止 Hero 上方出现多余系统雾带。
    @ViewBuilder
    func starveilHideTopScrollEdgeEffect() -> some View {
        #if os(iOS)
        if #available(iOS 26.0, *) {
            self.scrollEdgeEffectHidden(true, for: .top)
        } else {
            self
        }
        #else
        self
        #endif
    }

    /// iOS 26 海报边缘延展效果（对齐 JellyGo `.backgroundExtensionEffect()`）。
    @ViewBuilder
    func starveilBackgroundExtension() -> some View {
        #if os(iOS)
        if #available(iOS 26.0, *) {
            self.backgroundExtensionEffect()
        } else {
            self
        }
        #else
        self
        #endif
    }
}

private struct JellyGlassCardModifier: ViewModifier {
    @Environment(\.starveilTheme) private var theme
    let cornerRadius: CGFloat
    let highlighted: Bool
    let bordered: Bool

    func body(content: Content) -> some View {
        let shape = RoundedRectangle(cornerRadius: cornerRadius, style: .continuous)
        content
            .background(.ultraThinMaterial, in: shape)
            .background(highlighted ? theme.primary.opacity(0.22) : theme.glassFill, in: shape)
            .overlay(
                shape.strokeBorder(
                    highlighted ? theme.primary.opacity(0.9) : (bordered ? theme.glassBorder : Color.clear),
                    lineWidth: highlighted ? 1.5 : 0.5
                )
            )
            .contentShape(shape)
    }
}

private struct SmokedLiquidGlassRectModifier: ViewModifier {
    @Environment(\.starveilTheme) private var theme
    let cornerRadius: CGFloat

    func body(content: Content) -> some View {
        let shape = RoundedRectangle(cornerRadius: cornerRadius, style: .continuous)
        #if os(iOS)
        if #available(iOS 26.0, *) {
            content
                .glassEffect(.regular.tint(theme.onImageSurface.opacity(0.72)), in: shape)
                .overlay(shape.strokeBorder(theme.glassBorder, lineWidth: 0.6))
        } else {
            content
                .background(.ultraThinMaterial, in: shape)
                .background(theme.onImageSurface.opacity(0.72), in: shape)
                .overlay(shape.strokeBorder(theme.glassBorder, lineWidth: 0.6))
        }
        #else
        content
            .background(theme.surfaceElevated.opacity(0.92), in: shape)
            .overlay(shape.strokeBorder(theme.glassBorder, lineWidth: 0.6))
        #endif
    }
}

// MARK: - Zoom Navigation Transition (iOS 18+ 卡片原地放大展开详情)

private struct ZoomNamespaceKey: EnvironmentKey {
    static let defaultValue: Namespace.ID? = nil
}

public extension EnvironmentValues {
    var starveilZoomNamespace: Namespace.ID? {
        get { self[ZoomNamespaceKey.self] }
        set { self[ZoomNamespaceKey.self] = newValue }
    }
}

private struct StarveilZoomScopeModifier: ViewModifier {
    @Namespace private var namespace
    func body(content: Content) -> some View {
        content.environment(\.starveilZoomNamespace, namespace)
    }
}

private struct StarveilZoomSourceModifier: ViewModifier {
    let id: String
    @Environment(\.starveilZoomNamespace) private var namespace
    func body(content: Content) -> some View {
        #if os(iOS)
        if #available(iOS 18.0, *), let namespace {
            content.matchedTransitionSource(id: id, in: namespace)
        } else {
            content
        }
        #else
        content
        #endif
    }
}

private struct StarveilZoomDestinationModifier: ViewModifier {
    let id: String?
    @Environment(\.starveilZoomNamespace) private var namespace
    func body(content: Content) -> some View {
        #if os(iOS)
        if #available(iOS 18.0, *), let namespace, let id {
            content.navigationTransition(.zoom(sourceID: id, in: namespace))
        } else {
            content
        }
        #else
        content
        #endif
    }
}

public extension View {
    func starveilZoomScope() -> some View { modifier(StarveilZoomScopeModifier()) }
    func starveilZoomSource(_ id: String) -> some View { modifier(StarveilZoomSourceModifier(id: id)) }
    func starveilZoomDestination(_ id: String?) -> some View { modifier(StarveilZoomDestinationModifier(id: id)) }
}

@MainActor
public enum StarveilZoomContext {
    private struct PendingZoom {
        let vodId: Int
        let sourceId: String
        let at: CFAbsoluteTime
    }

    private static var pending: PendingZoom?

    public static func announce(vodId: Int, sourceId: String) {
        pending = PendingZoom(vodId: vodId, sourceId: sourceId, at: CFAbsoluteTimeGetCurrent())
    }

    public static func consumeSourceId(for vodId: Int) -> String? {
        defer { pending = nil }
        if let hit = pending, hit.vodId == vodId, CFAbsoluteTimeGetCurrent() - hit.at < 1.0 {
            return hit.sourceId
        }
        return nil
    }
}

import SwiftUI
#if canImport(UIKit)
import UIKit
#endif

/// 与页面本身刚性绑定的统一顶部导航栏：
/// - 静止在顶部时完全透明通透，与页面极光背景自然融合；
/// - 向上滚动时采用 iOS 26 原生 `.scrollEdgeEffectStyle(.soft, for: .top)` + 无边界渐进柔焦（`VariableBlurView`），
///   彻底避免生硬黑块与水平割裂线，同时保护状态栏与标题清晰可读；
/// - 支持 `revealsTitleOnScroll`（如个人中心：静止时让位给头像 Hero，上滑越过阈值后标题以 0.2s 顺滑渐入为纯白居中）；
/// - 保持原生 iOS 左边缘右滑返回手势全程可用。
public struct StarveilPageHeader<Trailing: View>: View {
    @Environment(\.starveilTheme) private var theme
    @Environment(\.dismiss) private var dismiss

    private let title: String
    private let blurProgress: CGFloat
    private let isTitleVisible: Bool
    private let trailing: Trailing

    public init(
        title: String = "",
        blurProgress: CGFloat = 0,
        isTitleVisible: Bool = true,
        @ViewBuilder trailing: () -> Trailing
    ) {
        self.title = title
        self.blurProgress = blurProgress
        self.isTitleVisible = isTitleVisible
        self.trailing = trailing()
    }

    public var body: some View {
        ZStack {
            if !title.isEmpty {
                Text(title)
                    .font(.headline.weight(.semibold))
                    .foregroundStyle(theme.onImage)
                    .lineLimit(1)
                    .padding(.horizontal, 56)
                    .opacity(isTitleVisible ? 1 : 0)
                    .scaleEffect(isTitleVisible ? 1 : 0.96)
                    .offset(y: isTitleVisible ? 0 : 4)
                    .animation(.easeOut(duration: 0.2), value: isTitleVisible)
            }

            HStack {
                StarveilGlassCircleButton(systemName: "chevron.left", size: 40) {
                    dismiss()
                }
                .accessibilityLabel("返回")

                Spacer(minLength: 0)
                trailing
            }
        }
        .padding(.horizontal, DesignSpacingToken.lg)
        .padding(.top, DesignSpacingToken.xxs)
        .padding(.bottom, DesignSpacingToken.xs)
        .frame(minHeight: 50)
        .background(softProgressiveBackdrop)
    }

    private var softProgressiveBackdrop: some View {
        VariableBlurView(startPoint: 1.0, endPoint: 0.28)
            .ignoresSafeArea(edges: .top)
            .padding(.bottom, -24)
            .opacity(Double(blurProgress))
            .allowsHitTesting(false)
    }
}

public extension StarveilPageHeader where Trailing == EmptyView {
    init(title: String = "", blurProgress: CGFloat = 0, isTitleVisible: Bool = true) {
        self.init(title: title, blurProgress: blurProgress, isTitleVisible: isTitleVisible) { EmptyView() }
    }
}

public extension View {
    /// 普通二级页（筛选、个人中心、AI 助手、会员、子页等）：顶部安全区内无边界渐进模糊导航头 + 隐藏系统 UINavigationBar。
    func starveilPageHeader(_ title: String, revealsTitleOnScroll: Bool = false) -> some View {
        starveilPageHeader(title, revealsTitleOnScroll: revealsTitleOnScroll) { EmptyView() }
    }

    /// 带右侧操作区的普通二级页无边界渐进模糊导航头。
    func starveilPageHeader<Trailing: View>(
        _ title: String,
        revealsTitleOnScroll: Bool = false,
        @ViewBuilder trailing: () -> Trailing
    ) -> some View {
        modifier(
            StarveilPageHeaderHostModifier(
                title: title,
                revealsTitleOnScroll: revealsTitleOnScroll,
                trailing: trailing()
            )
        )
    }

    /// 将当前 `ScrollView` 接入 iOS 26 柔和滚动边缘与顶栏渐进过渡。
    func starveilHeaderScrollTracking() -> some View {
        modifier(StarveilHeaderScrollTrackModifier())
    }

    /// 全出血海报顶图页（详情页、专题详情页）：顶栏悬浮叠加在海报之上，随页面 1:1 刚性滑动/缩放。
    func starveilFloatingBackHeader<Trailing: View>(
        @ViewBuilder trailing: () -> Trailing
    ) -> some View {
        self
            .overlay(alignment: .top) {
                StarveilPageHeader(title: "", trailing: trailing)
            }
            .starveilHiddenSystemNavBar()
    }

    /// 隐藏系统 UINavigationBar 并保持原生左边缘侧滑返回手势可用。
    @ViewBuilder
    func starveilHiddenSystemNavBar() -> some View {
        #if os(iOS)
        self
            .toolbar(.hidden, for: .navigationBar)
            .background(InteractivePopBridge().frame(width: 0, height: 0))
        #else
        self
        #endif
    }
}

private struct StarveilHeaderScrollSink: Sendable {
    let onScroll: @MainActor @Sendable (CGFloat) -> Void
}

private struct StarveilHeaderScrollSinkKey: EnvironmentKey {
    static let defaultValue: StarveilHeaderScrollSink? = nil
}

private extension EnvironmentValues {
    var starveilHeaderScrollSink: StarveilHeaderScrollSink? {
        get { self[StarveilHeaderScrollSinkKey.self] }
        set { self[StarveilHeaderScrollSinkKey.self] = newValue }
    }
}

private struct StarveilPageHeaderHostModifier<Trailing: View>: ViewModifier {
    let title: String
    let revealsTitleOnScroll: Bool
    let trailing: Trailing
    @State private var scrollOffset: CGFloat = 0

    private var blurProgress: CGFloat {
        min(max((scrollOffset - 4) / 36, 0), 1)
    }

    private var isTitleVisible: Bool {
        revealsTitleOnScroll ? scrollOffset > 52 : true
    }

    func body(content: Content) -> some View {
        content
            .environment(
                \.starveilHeaderScrollSink,
                StarveilHeaderScrollSink { offset in
                    let clamped = min(max(offset, 0), 120)
                    let quantized = (clamped * 2).rounded() / 2
                    if abs(quantized - scrollOffset) >= 0.5 {
                        scrollOffset = quantized
                    }
                }
            )
            .safeAreaInset(edge: .top, spacing: DesignSpacingToken.none) {
                StarveilPageHeader(
                    title: title,
                    blurProgress: blurProgress,
                    isTitleVisible: isTitleVisible,
                    trailing: { trailing }
                )
            }
            .starveilHiddenSystemNavBar()
    }
}

private struct StarveilHeaderScrollTrackModifier: ViewModifier {
    @Environment(\.starveilHeaderScrollSink) private var sink

    func body(content: Content) -> some View {
        trackedContent(content)
            .modifier(SoftTopScrollEdgeModifier())
    }

    @ViewBuilder
    private func trackedContent(_ content: Content) -> some View {
        if #available(iOS 18.0, macOS 15.0, *) {
            content.onScrollGeometryChange(for: CGFloat.self) { geo in
                max(0, geo.contentOffset.y + geo.contentInsets.top)
            } action: { _, offset in
                sink?.onScroll(offset)
            }
        } else {
            content
        }
    }
}

private struct SoftTopScrollEdgeModifier: ViewModifier {
    func body(content: Content) -> some View {
        #if os(iOS)
        if #available(iOS 26.0, *) {
            content.scrollEdgeEffectStyle(.soft, for: .top)
        } else {
            content
        }
        #else
        content
        #endif
    }
}

#if os(iOS)
private struct InteractivePopBridge: UIViewControllerRepresentable {
    func makeUIViewController(context: Context) -> InteractivePopController {
        InteractivePopController()
    }

    func updateUIViewController(_ uiViewController: InteractivePopController, context: Context) {
        uiViewController.attachIfNeeded()
    }
}

private final class InteractivePopController: UIViewController, UIGestureRecognizerDelegate {
    override func viewWillAppear(_ animated: Bool) {
        super.viewWillAppear(animated)
        attachIfNeeded()
    }

    override func didMove(toParent parent: UIViewController?) {
        super.didMove(toParent: parent)
        attachIfNeeded()
    }

    func attachIfNeeded() {
        guard let nav = navigationController, let gesture = nav.interactivePopGestureRecognizer else { return }
        gesture.isEnabled = true
        gesture.delegate = self
    }

    func gestureRecognizerShouldBegin(_ gestureRecognizer: UIGestureRecognizer) -> Bool {
        (navigationController?.viewControllers.count ?? 0) > 1
    }
}
#endif

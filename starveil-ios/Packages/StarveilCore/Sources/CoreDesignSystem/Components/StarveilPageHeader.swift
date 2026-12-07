import SwiftUI
#if canImport(UIKit)
import UIKit
#endif

/// 与页面本身刚性绑定的统一顶部导航栏：
/// 彻底消除 `NavigationStack` 在隐藏/显示系统 `UINavigationBar` 之间切换时的返回键漂移、标题偏移与安全区跳动，
/// 并保持原生 iOS 左边缘右滑返回手势全程可用。
public struct StarveilPageHeader<Trailing: View>: View {
    @Environment(\.starveilTheme) private var theme
    @Environment(\.dismiss) private var dismiss

    private let title: String
    private let trailing: Trailing

    public init(title: String = "", @ViewBuilder trailing: () -> Trailing) {
        self.title = title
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
    }
}

public extension StarveilPageHeader where Trailing == EmptyView {
    init(title: String = "") {
        self.init(title: title) { EmptyView() }
    }
}

public extension View {
    /// 普通二级页（筛选、个人中心、AI 助手、会员、子页等）：顶部安全区内固定刚性导航头 + 隐藏系统 UINavigationBar。
    func starveilPageHeader(_ title: String) -> some View {
        starveilPageHeader(title) { EmptyView() }
    }

    /// 带右侧操作区的普通二级页刚性导航头。
    func starveilPageHeader<Trailing: View>(
        _ title: String,
        @ViewBuilder trailing: () -> Trailing
    ) -> some View {
        self
            .safeAreaInset(edge: .top, spacing: DesignSpacingToken.none) {
                StarveilPageHeader(title: title, trailing: trailing)
            }
            .starveilHiddenSystemNavBar()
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

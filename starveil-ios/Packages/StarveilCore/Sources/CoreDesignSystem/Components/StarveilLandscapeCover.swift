import SwiftUI
#if os(iOS)
import UIKit
#endif

/// 横屏全屏弹层的直接关闭动作：注入到当前可见模态环境中，支持关闭完成后的续接回调（如跳 VIP 页）。
public struct StarveilLandscapeDismissAction: Sendable {
    public typealias Completion = @MainActor @Sendable () -> Void
    private let handler: @MainActor @Sendable (Completion?) -> Void

    public init(_ handler: @escaping @MainActor @Sendable (Completion?) -> Void = { $0?() }) {
        self.handler = handler
    }

    @MainActor
    public func callAsFunction(then completion: Completion? = nil) {
        handler(completion)
    }
}

private struct StarveilLandscapeDismissKey: EnvironmentKey {
    static let defaultValue = StarveilLandscapeDismissAction()
}

public extension EnvironmentValues {
    var starveilDismissLandscape: StarveilLandscapeDismissAction {
        get { self[StarveilLandscapeDismissKey.self] }
        set { self[StarveilLandscapeDismissKey.self] = newValue }
    }
}

public extension View {
    /// 影院黑幕对称横屏弹层（`Bool` 绑定版）：
    /// 进入：淡入纯黑幕 → 旋转横屏 → 淡现横屏播放器（彻底杜绝闪竖屏）；
    /// 退出：淡隐至纯黑幕 → 单次旋转回竖屏 → 淡出至竖屏底页（彻底杜绝竖→横→竖回弹）。
    func starveilLandscapeCover<Modal: View>(
        isPresented: Binding<Bool>,
        onDismiss: (() -> Void)? = nil,
        @ViewBuilder content: @escaping () -> Modal
    ) -> some View {
        let itemBinding = Binding<LandscapeBoolToken?>(
            get: { isPresented.wrappedValue ? LandscapeBoolToken() : nil },
            set: { if $0 == nil { isPresented.wrappedValue = false } }
        )
        return starveilLandscapeCover(item: itemBinding, onDismiss: onDismiss) { _ in content() }
    }

    /// 影院黑幕对称横屏弹层（`Identifiable` 绑定版）。
    func starveilLandscapeCover<Item: Identifiable, Modal: View>(
        item: Binding<Item?>,
        onDismiss: (() -> Void)? = nil,
        @ViewBuilder content: @escaping (Item) -> Modal
    ) -> some View {
        modifier(StarveilLandscapeCoverModifier(item: item, onDismiss: onDismiss, modalBuilder: content))
    }
}

private struct LandscapeBoolToken: Identifiable {
    let id = 1
}

private struct StarveilLandscapeCoverModifier<Item: Identifiable, Modal: View>: ViewModifier {
    @Environment(\.starveilTheme) private var theme
    @Environment(\.starveilLoginPrompt) private var loginPrompt
    @Binding var item: Item?
    let onDismiss: (() -> Void)?
    let modalBuilder: (Item) -> Modal
    #if os(iOS)
    @StateObject private var presenter = StarveilLandscapePresenter()
    #endif

    func body(content: Content) -> some View {
        #if os(iOS)
        content
            .onChange(of: item?.id) { _ in syncPresentation() }
            .onAppear {
                if item != nil {
                    syncPresentation()
                } else if !presenter.isActive {
                    StarveilOrientationController.shared.lockPortrait()
                }
            }
        #else
        content.sheet(item: $item, onDismiss: onDismiss, content: modalBuilder)
        #endif
    }

    #if os(iOS)
    private func syncPresentation() {
        if let activeItem = item {
            let dismissAction = StarveilLandscapeDismissAction { afterDismiss in
                // 必须在触发 host.dismiss 之前先清空 item：
                // UIKit 退出全屏模态时会重新触发底层页面 .onAppear，若此时 item 仍非 nil，
                // 会误重入 present() 并把全局 supportedMask 重新锁回横屏。
                item = nil
                presenter.dismiss {
                    onDismiss?()
                    afterDismiss?()
                }
            }
            let wrapped = AnyView(
                modalBuilder(activeItem)
                    .environment(\.starveilTheme, theme)
                    .environment(\.starveilLoginPrompt, loginPrompt)
                    .environment(\.starveilDismissLandscape, dismissAction)
                    .preferredColorScheme(.dark)
            )
            presenter.present(
                view: wrapped,
                key: AnyHashable(activeItem.id),
                backdropColor: theme.onImageSurface.uiKitColor
            )
        } else {
            presenter.dismiss { onDismiss?() }
        }
    }
    #endif
}

#if os(iOS)
@MainActor
private final class StarveilCurtainState: ObservableObject {
    @Published var isVisible = false
}

private struct StarveilCurtainWrapper: View {
    @Environment(\.starveilTheme) private var theme
    @ObservedObject var state: StarveilCurtainState
    let content: AnyView

    var body: some View {
        ZStack {
            theme.onImageSurface.ignoresSafeArea()
            content
                .opacity(state.isVisible ? 1 : 0)
                .animation(.easeOut(duration: 0.16), value: state.isVisible)
        }
    }
}

@MainActor
private final class StarveilLandscapePresenter: ObservableObject {
    private weak var presentedController: StarveilLandscapeHostingController?
    private var presentedKey: AnyHashable?
    private var isDismissing = false
    private var pendingDismiss: (() -> Void)?

    var isActive: Bool {
        presentedController != nil || isDismissing || pendingDismiss != nil
    }

    func present(view: AnyView, key: AnyHashable, backdropColor: UIColor) {
        guard !isDismissing, pendingDismiss == nil else { return }
        if let existing = presentedController {
            if presentedKey != key {
                presentedKey = key
                existing.updateContent(view)
            }
            return
        }
        guard let host = Self.topmostPresenter(),
              host.presentedViewController == nil,
              !host.isBeingDismissed else { return }
        let controller = makeController(view: view, backdropColor: backdropColor)
        presentedController = controller
        presentedKey = key
        isDismissing = false
        pendingDismiss = nil

        StarveilOrientationController.shared.prepareForLandscapeModal()
        host.present(controller, animated: true) { [weak self, weak controller] in
            guard let self, let controller else { return }
            self.handlePresentCompleted(controller: controller)
        }
    }

    private func makeController(view: AnyView, backdropColor: UIColor) -> StarveilLandscapeHostingController {
        let controller = StarveilLandscapeHostingController(
            content: view,
            curtain: StarveilCurtainState(),
            backdropColor: backdropColor
        )
        controller.onExternalDismiss = { [weak self, weak controller] in
            guard let self, let controller, self.presentedController === controller, !self.isDismissing else { return }
            self.presentedController = nil
            self.presentedKey = nil
            StarveilOrientationController.shared.lockPortrait()
        }
        return controller
    }

    private func handlePresentCompleted(controller: StarveilLandscapeHostingController) {
        if controller.presentingViewController == nil {
            presentedController = nil
            presentedKey = nil
            StarveilOrientationController.shared.lockPortrait()
            return
        }
        if let queued = pendingDismiss {
            pendingDismiss = nil
            dismiss(completion: queued)
            return
        }
        StarveilOrientationController.shared.lockLandscape()
        controller.scheduleLandscapeRevealFallback()
    }

    func dismiss(completion: @escaping () -> Void) {
        guard let controller = presentedController, !isDismissing, pendingDismiss == nil else { return }
        if controller.isBeingPresented {
            pendingDismiss = completion
            return
        }
        isDismissing = true
        controller.curtain.isVisible = false
        Task { @MainActor [weak self, weak controller] in
            try? await Task.sleep(for: .milliseconds(120))
            guard let self, let controller else { return }
            controller.beginPortraitReturn { [weak self, weak controller] in
                guard let self, let controller else { return }
                let host = controller.presentingViewController ?? controller
                host.dismiss(animated: true) { [weak self] in
                    self?.finishDismiss(completion: completion)
                }
            }
        }
    }

    private func finishDismiss(completion: @escaping () -> Void) {
        presentedController = nil
        presentedKey = nil
        isDismissing = false
        StarveilOrientationController.shared.lockPortrait()
        completion()
        Task { @MainActor [weak self] in
            try? await Task.sleep(for: .milliseconds(180))
            guard let self, !self.isActive else { return }
            if StarveilOrientationController.shared.supportedMask != .portrait
                || StarveilOrientationController.shared.isCurrentlyLandscape {
                StarveilOrientationController.shared.lockPortrait()
            }
        }
    }

    private static func topmostPresenter() -> UIViewController? {
        let windows = UIApplication.shared.connectedScenes
            .compactMap { $0 as? UIWindowScene }
            .flatMap(\.windows)
        let keyWindow = windows.first(where: \.isKeyWindow) ?? windows.first
        var current = keyWindow?.rootViewController
        while let presented = current?.presentedViewController {
            current = presented
        }
        return current
    }
}

private final class StarveilLandscapeHostingController: UIHostingController<StarveilCurtainWrapper> {
    let curtain: StarveilCurtainState
    var onExternalDismiss: (() -> Void)?
    private var allowPortraitForDismiss = false
    private var onPortraitSettled: (() -> Void)?

    init(content: AnyView, curtain: StarveilCurtainState, backdropColor: UIColor) {
        self.curtain = curtain
        super.init(rootView: StarveilCurtainWrapper(state: curtain, content: content))
        modalPresentationStyle = .fullScreen
        modalTransitionStyle = .crossDissolve
        view.backgroundColor = backdropColor
    }

    @available(*, unavailable)
    required init?(coder aDecoder: NSCoder) {
        nil
    }

    override var shouldAutorotate: Bool { true }

    override var supportedInterfaceOrientations: UIInterfaceOrientationMask {
        allowPortraitForDismiss ? .portrait : [.landscapeLeft, .landscapeRight]
    }

    override var preferredInterfaceOrientationForPresentation: UIInterfaceOrientation {
        allowPortraitForDismiss ? .portrait : .landscapeRight
    }

    override var prefersStatusBarHidden: Bool { true }

    override var prefersHomeIndicatorAutoHidden: Bool { true }

    override func viewDidDisappear(_ animated: Bool) {
        super.viewDidDisappear(animated)
        if isBeingDismissed || presentingViewController == nil {
            onExternalDismiss?()
        }
    }

    override func viewDidLayoutSubviews() {
        super.viewDidLayoutSubviews()
        let size = view.bounds.size
        if allowPortraitForDismiss {
            if size.height > size.width {
                completePortraitReturnIfNeeded()
            }
        } else if size.width > size.height, !curtain.isVisible {
            curtain.isVisible = true
        }
    }

    func updateContent(_ content: AnyView) {
        rootView = StarveilCurtainWrapper(state: curtain, content: content)
    }

    func scheduleLandscapeRevealFallback() {
        if view.bounds.width > view.bounds.height {
            curtain.isVisible = true
            return
        }
        Task { @MainActor [weak self] in
            try? await Task.sleep(for: .milliseconds(360))
            guard let self, !self.allowPortraitForDismiss else { return }
            self.curtain.isVisible = true
        }
    }

    func beginPortraitReturn(then settled: @escaping () -> Void) {
        allowPortraitForDismiss = true
        onPortraitSettled = settled
        StarveilOrientationController.shared.lockPortrait()
        if view.bounds.height > view.bounds.width {
            completePortraitReturnIfNeeded()
            return
        }
        Task { @MainActor [weak self] in
            try? await Task.sleep(for: .milliseconds(360))
            self?.completePortraitReturnIfNeeded()
        }
    }

    private func completePortraitReturnIfNeeded() {
        guard let callback = onPortraitSettled else { return }
        onPortraitSettled = nil
        callback()
    }
}
#endif

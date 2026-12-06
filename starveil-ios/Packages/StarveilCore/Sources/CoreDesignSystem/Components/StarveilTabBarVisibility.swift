import SwiftUI
#if canImport(UIKit)
import UIKit
#endif

public extension View {
    /// 统一同步 iOS 18+/26 浮空 Liquid Glass Dock 显示/隐藏，避免子页 `.toolbar(.hidden, for: .tabBar)` 导致的返回延迟与生硬闪烁。
    func starveilTabBarHidden(_ isHidden: Bool) -> some View {
        modifier(StarveilTabBarVisibilityModifier(isHidden: isHidden))
    }
}

private struct StarveilTabBarVisibilityModifier: ViewModifier {
    let isHidden: Bool

    func body(content: Content) -> some View {
        #if os(iOS)
        if #available(iOS 18.0, *) {
            content.background(StarveilTabBarBridgeView(isHidden: isHidden))
        } else {
            content.toolbar(isHidden ? .hidden : .visible, for: .tabBar)
        }
        #else
        content
        #endif
    }
}

#if os(iOS)
@available(iOS 18.0, *)
private struct StarveilTabBarBridgeView: UIViewControllerRepresentable {
    let isHidden: Bool

    func makeUIViewController(context: Context) -> StarveilTabBarBridgeController {
        let controller = StarveilTabBarBridgeController()
        controller.shouldHide = isHidden
        return controller
    }

    func updateUIViewController(_ uiViewController: StarveilTabBarBridgeController, context: Context) {
        uiViewController.shouldHide = isHidden
    }
}

@available(iOS 18.0, *)
private final class StarveilTabBarBridgeController: UIViewController {
    var shouldHide = false {
        didSet {
            guard oldValue != shouldHide else { return }
            applyVisibility(shouldHide, animated: true)
        }
    }

    override func didMove(toParent parent: UIViewController?) {
        super.didMove(toParent: parent)
        if parent != nil {
            applyVisibility(shouldHide, animated: false)
        }
    }

    override func viewWillAppear(_ animated: Bool) {
        super.viewWillAppear(animated)
        guard let tabBarController = resolvedTabBarController else { return }
        if let coordinator = transitionCoordinator, isReturningToRoot(coordinator) {
            coordinator.animate(alongsideTransition: { _ in
                if tabBarController.isTabBarHidden {
                    tabBarController.setTabBarHidden(false, animated: animated)
                }
            }, completion: { [weak self] context in
                guard let self else { return }
                if context.isCancelled {
                    self.applyVisibility(self.shouldHide, animated: true)
                }
            })
        } else {
            applyVisibility(shouldHide, animated: animated)
        }
    }

    override func viewDidAppear(_ animated: Bool) {
        super.viewDidAppear(animated)
        if navigationController?.viewControllers.count == 1 {
            applyVisibility(false, animated: true)
        }
    }

    override func viewWillDisappear(_ animated: Bool) {
        super.viewWillDisappear(animated)
        guard let coordinator = transitionCoordinator,
              let rootVC = navigationController?.viewControllers.first,
              coordinator.viewController(forKey: .from) === rootVC,
              let count = navigationController?.viewControllers.count,
              count > 1 else {
            return
        }
        applyVisibility(true, animated: animated)
    }

    override func viewWillTransition(to size: CGSize, with coordinator: UIViewControllerTransitionCoordinator) {
        super.viewWillTransition(to: size, with: coordinator)
        coordinator.animate(alongsideTransition: nil) { [weak self] _ in
            guard let self else { return }
            self.applyVisibility(self.shouldHide, animated: false)
        }
    }

    private func applyVisibility(_ hidden: Bool, animated: Bool) {
        guard let tabBarController = resolvedTabBarController else { return }
        guard tabBarController.isTabBarHidden != hidden else { return }
        tabBarController.setTabBarHidden(hidden, animated: animated)
    }

    private var resolvedTabBarController: UITabBarController? {
        if let direct = tabBarController { return direct }
        var current = parent
        while let controller = current {
            if let tabBar = controller as? UITabBarController { return tabBar }
            if let tabBar = controller.tabBarController { return tabBar }
            current = controller.parent
        }
        return nil
    }

    private func isReturningToRoot(_ coordinator: UIViewControllerTransitionCoordinator) -> Bool {
        guard let rootVC = navigationController?.viewControllers.first,
              let toVC = coordinator.viewController(forKey: .to) else {
            return false
        }
        return toVC === rootVC
    }
}
#endif

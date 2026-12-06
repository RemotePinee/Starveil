import Foundation
/// 横屏下基于真实硬件方向的非对称边缘留白（按当前 `landscapeLeft / landscapeRight` 判断灵动岛/刘海在哪一侧，
/// 有刘海/灵动岛的一侧动态采用该机型真实 `safeAreaInsets` + 呼吸边距，无遮挡一侧只留轻量贴边边距，适配全机型）。
public struct StarveilLandscapeEdgeInsets: Equatable, Sendable {
    public let leading: CGFloat
    public let trailing: CGFloat
    public let top: CGFloat
    public let bottom: CGFloat

    public init(leading: CGFloat = 14, trailing: CGFloat = 14, top: CGFloat = 12, bottom: CGFloat = 12) {
        self.leading = leading
        self.trailing = trailing
        self.top = top
        self.bottom = bottom
    }
}

#if os(iOS)
import UIKit

/// 全局屏幕方向锁控制器：常规浏览锁竖屏，横屏播放器单次精确旋转；仅当系统转场期拒绝更新时自动补发一次，既不卡横屏也不来回回弹。
@MainActor
public final class StarveilOrientationController {
    public static let shared = StarveilOrientationController()

    public private(set) var supportedMask: UIInterfaceOrientationMask = .portrait

    public var isCurrentlyLandscape: Bool {
        for scene in UIApplication.shared.connectedScenes {
            guard let windowScene = scene as? UIWindowScene else { continue }
            if windowScene.effectiveGeometry.interfaceOrientation.isLandscape {
                return true
            }
        }
        return false
    }

    /// 实时查询当前窗口的横屏非对称安全留白（不写死机型数值，自动区分灵动岛/刘海在左、在右或无刘海机型）。
    public func landscapeEdgeInsets(
        baseMargin: CGFloat = 14,
        verticalMargin: CGFloat = 12
    ) -> StarveilLandscapeEdgeInsets {
        guard let windowScene = UIApplication.shared.connectedScenes.compactMap({ $0 as? UIWindowScene }).first,
              let window = windowScene.windows.first(where: \.isKeyWindow) ?? windowScene.windows.first else {
            return StarveilLandscapeEdgeInsets(
                leading: baseMargin,
                trailing: baseMargin,
                top: verticalMargin,
                bottom: verticalMargin
            )
        }
        let orientation = windowScene.effectiveGeometry.interfaceOrientation
        let safe = window.safeAreaInsets
        let islandPadding: CGFloat = 8
        let leading: CGFloat
        let trailing: CGFloat
        switch orientation {
        case .landscapeRight:
            // 灵动岛/刘海位于屏幕左侧，右侧无遮挡
            leading = safe.left > 0 ? safe.left + islandPadding : baseMargin
            trailing = baseMargin
        case .landscapeLeft:
            // 灵动岛/刘海位于屏幕右侧，左侧无遮挡
            leading = baseMargin
            trailing = safe.right > 0 ? safe.right + islandPadding : baseMargin
        default:
            leading = max(baseMargin, safe.left)
            trailing = max(baseMargin, safe.right)
        }
        let top = max(verticalMargin, safe.top > 0 ? verticalMargin : verticalMargin)
        let bottom = max(verticalMargin, safe.bottom > 0 ? verticalMargin : verticalMargin)
        return StarveilLandscapeEdgeInsets(leading: leading, trailing: trailing, top: top, bottom: bottom)
    }

    /// 放开横屏方向许可，不立即旋转当前竖屏底页。
    public func prepareForLandscapeModal() {
        supportedMask = [.landscapeLeft, .landscapeRight]
    }

    public func lockLandscape() {
        let target: UIInterfaceOrientationMask = [.landscapeLeft, .landscapeRight]
        supportedMask = target
        notifyAllWindows()
        guard !isCurrentlyLandscape else { return }
        requestGeometry(mask: .landscapeRight, expectedSupport: target, retriesRemaining: 2)
    }

    public func lockPortrait() {
        supportedMask = .portrait
        notifyAllWindows()
        guard isCurrentlyLandscape else { return }
        requestGeometry(mask: .portrait, expectedSupport: .portrait, retriesRemaining: 2)
    }

    private func notifyAllWindows() {
        for scene in UIApplication.shared.connectedScenes {
            guard let windowScene = scene as? UIWindowScene else { continue }
            for window in windowScene.windows {
                var controller = window.rootViewController
                while let current = controller {
                    current.setNeedsUpdateOfSupportedInterfaceOrientations()
                    controller = current.presentedViewController
                }
            }
        }
    }

    private func requestGeometry(
        mask: UIInterfaceOrientationMask,
        expectedSupport: UIInterfaceOrientationMask,
        retriesRemaining: Int
    ) {
        for scene in UIApplication.shared.connectedScenes {
            guard let windowScene = scene as? UIWindowScene else { continue }
            let prefs = UIWindowScene.GeometryPreferences.iOS(interfaceOrientations: mask)
            windowScene.requestGeometryUpdate(prefs) { [weak self] _ in
                guard retriesRemaining > 0 else { return }
                Task { @MainActor [weak self] in
                    try? await Task.sleep(for: .milliseconds(140))
                    guard let self, self.supportedMask == expectedSupport else { return }
                    let needsRetry = (expectedSupport == .portrait)
                        ? self.isCurrentlyLandscape
                        : !self.isCurrentlyLandscape
                    guard needsRetry else { return }
                    self.notifyAllWindows()
                    self.requestGeometry(
                        mask: mask,
                        expectedSupport: expectedSupport,
                        retriesRemaining: retriesRemaining - 1
                    )
                }
            }
        }
    }
}
#else
@MainActor
public final class StarveilOrientationController {
    public static let shared = StarveilOrientationController()
    public var isCurrentlyLandscape: Bool { false }
    public func landscapeEdgeInsets(
        baseMargin: CGFloat = 14,
        verticalMargin: CGFloat = 12
    ) -> StarveilLandscapeEdgeInsets {
        StarveilLandscapeEdgeInsets(
            leading: baseMargin,
            trailing: baseMargin,
            top: verticalMargin,
            bottom: verticalMargin
        )
    }
    public func prepareForLandscapeModal() {}
    public func lockLandscape() {}
    public func lockPortrait() {}
}
#endif

import CoreDesignSystem
import StarveilAppKit
import SwiftUI
#if os(iOS)
import UIKit

final class StarveilAppDelegate: NSObject, UIApplicationDelegate {
    func application(
        _ application: UIApplication,
        supportedInterfaceOrientationsFor window: UIWindow?
    ) -> UIInterfaceOrientationMask {
        StarveilOrientationController.shared.supportedMask
    }
}
#endif

/// Starveil iOS 应用入口。
@main
struct StarveilApp: App {
    #if os(iOS)
    @UIApplicationDelegateAdaptor(StarveilAppDelegate.self) private var appDelegate
    #endif

    init() {
        Task.detached(priority: .userInitiated) {
            await StarveilLottieView.preload(named: "splash_loading")
            await StarveilLottieView.preload(named: "home_logo_ai")
        }
    }

    var body: some Scene {
        WindowGroup {
            StarveilRootView()
        }
    }
}

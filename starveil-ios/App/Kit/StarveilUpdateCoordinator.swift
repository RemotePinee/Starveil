import CoreModel
import Foundation
import StarveilData

/// iOS 在线更新状态协调器：启动静默检查 + 个人中心手动触发 + 强制更新回前台复检。
@MainActor
final class StarveilUpdateCoordinator: ObservableObject {
    @Published var activeOffer: AppVersion?

    private var hasCheckedOnLaunch = false
    private var isChecking = false
    private let currentBuildCode: Int
    private let currentVersionName: String

    init(bundle: Bundle = .main) {
        let info = AppVersion.currentBundleVersion(bundle: bundle)
        self.currentVersionName = info.name
        self.currentBuildCode = info.code
    }

    var currentVersionLabel: String {
        "v\(currentVersionName) (\(currentBuildCode))"
    }

    /// 冷启动检查一次（静默失败，避免无网或老后端打扰用户）。
    func checkOnLaunch(repository: UpdateRepository?) async {
        guard !hasCheckedOnLaunch, !isChecking, let repository else { return }
        hasCheckedOnLaunch = true
        isChecking = true
        defer { isChecking = false }
        if case let .success(latest) = await repository.fetchLatestVersion(),
           latest.isNewerThan(currentBuildCode) {
            activeOffer = latest
        }
    }

    /// 个人中心手动「检查更新」：有新版弹出更新窗并返回 nil，否则返回明确文案。
    func checkManually(repository: UpdateRepository?) async -> String? {
        guard !isChecking else { return nil }
        guard let repository else { return "未初始化更新服务" }
        isChecking = true
        defer { isChecking = false }
        switch await repository.fetchLatestVersion() {
        case let .success(latest):
            if latest.isNewerThan(currentBuildCode) {
                activeOffer = latest
                return nil
            }
            return "当前已是最新版本 \(currentVersionLabel)"
        case let .failure(error):
            return "检查更新失败：\(error.userMessage)"
        }
    }

    /// 强制更新弹窗展示期间切回前台时复检：若服务端已撤回强制或已升级则自动解除。
    func recheckIfForced(repository: UpdateRepository?) async {
        guard activeOffer?.force == true, !isChecking, let repository else { return }
        isChecking = true
        defer { isChecking = false }
        if case let .success(latest) = await repository.fetchLatestVersion() {
            activeOffer = latest.isNewerThan(currentBuildCode) ? latest : nil
        }
    }

    func dismissIfAllowed() {
        guard activeOffer?.force != true else { return }
        activeOffer = nil
    }
}

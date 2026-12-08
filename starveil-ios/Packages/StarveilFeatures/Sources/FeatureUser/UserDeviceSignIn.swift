import CoreCommon
import CoreModel
import StarveilData
#if canImport(UIKit)
import UIKit
#endif

/// 设备账号一键登录结果（区分「设备登录失败」与「登录成功但资料同步失败」两种文案）。
public enum UserDeviceSignInOutcome: Sendable {
    case success(UserDetail)
    case loginFailed(AppError)
    case syncFailed(AppError)
}

/// 设备账号（RDA）登录：登录框「本机一键免密登录」与冷启动静默设备登录共用同一条链路。
public enum UserDeviceSignIn {
    /// 冷启动是否应静默设备登录（对齐安卓 `shouldSilentSignIn`）：
    /// 未开强制登录、后台允许设备登录、且用户没有主动退出过登录。
    public static func shouldSilentSignIn(policy: AuthPolicyConfig) -> Bool {
        !policy.forceLogin && policy.supportsDeviceLogin
            && !DeviceCredentialStore.isSilentSignInSuppressed
    }

    public static func signIn(
        repository: UserCenterRepository,
        includeRecovery: Bool
    ) async -> UserDeviceSignInOutcome {
        let token = DeviceCredentialStore.loadOrCreateToken()
        #if canImport(UIKit)
        let deviceName = await UIDevice.current.name
        let vendorId = await UIDevice.current.identifierForVendor?.uuidString
        #else
        let deviceName = "iPhone"
        let vendorId: String? = nil
        #endif
        let recovery = includeRecovery ? DeviceCredentialStore.recoveryAnchor(vendorId: vendorId) : ""
        switch await repository.deviceLogin(token: token, deviceName: deviceName, recovery: recovery) {
        case let .success(returnedToken):
            // 设备会话已经建立（服务端已发 cookie）就算登录成功：此前被退登录压制过的话，
            // 从这一刻起解除压制，资料同步失败不该让下次冷启动继续不登录（对齐安卓 `deviceSignInNow`）。
            DeviceCredentialStore.saveToken(returnedToken)
            DeviceCredentialStore.clearSilentSignInSuppression()
            switch await repository.fetchDetail() {
            case let .success(detail):
                return .success(detail)
            case let .failure(error):
                return .syncFailed(error)
            }
        case let .failure(error):
            return .loginFailed(error)
        }
    }
}

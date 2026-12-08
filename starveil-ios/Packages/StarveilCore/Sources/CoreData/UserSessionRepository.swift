import CoreCommon
import CoreModel
import CoreNetwork
import Foundation

/// 用户会话仓储契约：登录与登出原子清理 Cookie 与全部快照。
public protocol UserSessionRepository: Sendable {
    func cachedUser() async -> AuthUser?
    /// 本地是否持有有效登录会话。判定口径与安卓 `Session.isLoggedIn` 一致：看 `user_id` cookie，
    /// 不看资料快照——快照存在 Caches 里可能被系统回收，那时 cookie 仍有效，不能误判成游客
    /// 再走一次静默设备登录，把用户的真实账号顶掉。
    func hasActiveSession() async -> Bool
    func logout() async
}

public extension UserSessionRepository {
    /// 旧实现的兜底：没有 cookie 视线的实现按「有资料快照即算登录」处理。
    func hasActiveSession() async -> Bool {
        await cachedUser() != nil
    }
}

public actor LiveUserSessionRepository: UserSessionRepository {
    private static let userSnapshotKey = "auth_user"

    private let cookieStore: KeychainCookieStore
    private let snapshotStore: SnapshotStore
    /// `clientEvents` 非空时，登出顺手清空埋点队列：队列里的点击是上一个账号的行为，
    /// 留到下一个账号登录后再发会被服务端记到新账号头上（安卓共用会话 DataStore，等价行为）。
    private let clientEvents: ClientEventRepository?

    public init(
        cookieStore: KeychainCookieStore,
        snapshotStore: SnapshotStore,
        clientEvents: ClientEventRepository? = nil
    ) {
        self.cookieStore = cookieStore
        self.snapshotStore = snapshotStore
        self.clientEvents = clientEvents
    }

    public func cachedUser() async -> AuthUser? {
        await snapshotStore.read(key: Self.userSnapshotKey, as: AuthUser.self)
    }

    public func hasActiveSession() async -> Bool {
        await cookieStore.loginUserID() != nil
    }

    public func logout() async {
        clientEvents?.clear()
        await cookieStore.clearAll()
        await snapshotStore.clearAll()
    }
}

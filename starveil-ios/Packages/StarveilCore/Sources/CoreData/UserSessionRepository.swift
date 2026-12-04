import CoreCommon
import CoreModel
import CoreNetwork
import Foundation

/// 用户会话仓储契约：登录与登出原子清理 Cookie 与全部快照。
public protocol UserSessionRepository: Sendable {
    func cachedUser() async -> AuthUser?
    func logout() async
}

public actor LiveUserSessionRepository: UserSessionRepository {
    private static let userSnapshotKey = "auth_user"

    private let cookieStore: KeychainCookieStore
    private let snapshotStore: SnapshotStore

    public init(cookieStore: KeychainCookieStore, snapshotStore: SnapshotStore) {
        self.cookieStore = cookieStore
        self.snapshotStore = snapshotStore
    }

    public func cachedUser() async -> AuthUser? {
        await snapshotStore.read(key: Self.userSnapshotKey, as: AuthUser.self)
    }

    public func logout() async {
        await cookieStore.clearAll()
        await snapshotStore.clearAll()
    }
}

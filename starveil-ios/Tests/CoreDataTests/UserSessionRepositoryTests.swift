import CoreNetwork
import Foundation
@testable import StarveilData
import XCTest

/// 登出必须把埋点队列一起清掉：队列里的点击属于上一个账号，
/// 留到下一个账号登录后再发，会被服务端按当时的会话记到新账号头上。
final class UserSessionRepositoryTests: XCTestCase {
    private final class FakeEventRepository: ClientEventRepository, @unchecked Sendable {
        private let lock = NSLock()
        private var clearedCount = 0

        func reportVodCardClick(vodId: Int, target: ClientEventTarget, positionIndex: Int) {}
        func flush() async {}

        func clear() {
            lock.lock()
            defer { lock.unlock() }
            clearedCount += 1
        }

        func cleared() -> Int {
            lock.lock()
            defer { lock.unlock() }
            return clearedCount
        }
    }

    func testLogoutClearsPendingClientEvents() async {
        let events = FakeEventRepository()
        let tempDir = FileManager.default.temporaryDirectory
            .appendingPathComponent("starveil_session_test_\(UUID().uuidString)", isDirectory: true)
        defer { try? FileManager.default.removeItem(at: tempDir) }

        let repo = LiveUserSessionRepository(
            cookieStore: KeychainCookieStore(),
            snapshotStore: SnapshotStore(directory: tempDir),
            clientEvents: events
        )
        await repo.logout()
        XCTAssertEqual(events.cleared(), 1, "登出要清空埋点队列，避免事件记到下一个账号头上")
    }
}

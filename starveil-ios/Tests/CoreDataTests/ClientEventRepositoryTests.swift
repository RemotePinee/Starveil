import Foundation
@testable import StarveilData
import XCTest

/// 埋点队列的契约：字段与 `POST v1.client/event` 一一对应；成功出队、限流/故障留队、非法丢弃；
/// 队列落盘且有条数上限，进程被杀后还能补发。
final class ClientEventRepositoryTests: XCTestCase {
    private actor FakeTransport: ClientEventTransport {
        private var outcomes: [ClientEventDelivery]
        private var sent: [[String: String]] = []

        init(outcomes: [ClientEventDelivery]) {
            self.outcomes = outcomes
        }

        func deliver(_ fields: [String: String]) async -> ClientEventDelivery {
            sent.append(fields)
            return outcomes.isEmpty ? .delivered : outcomes.removeFirst()
        }

        func sentFields() -> [[String: String]] { sent }
    }

    private func makeSuite() -> String {
        "starveil.client_event.test.\(UUID().uuidString)"
    }

    func testDeliversCardClickWithServerFields() async {
        let transport = FakeTransport(outcomes: [.delivered])
        let repo = LiveClientEventRepository(transport: transport, suiteName: makeSuite())

        repo.reportVodCardClick(vodId: 952, target: .detail, positionIndex: 2)
        XCTAssertEqual(repo.pendingCount(), 1, "点卡片必须先同步入队，不能等 Task")
        await repo.flush()

        let sent = await transport.sentFields()
        XCTAssertEqual(sent.count, 1)
        XCTAssertEqual(sent.first?["event"], "vod_card_click")
        XCTAssertEqual(sent.first?["vod_id"], "952")
        XCTAssertEqual(sent.first?["target"], "detail")
        XCTAssertEqual(sent.first?["position"], "assistant:2")
        XCTAssertEqual(sent.first?["platform"], "ios")
        XCTAssertEqual(repo.pendingCount(), 0)
    }

    func testRetryKeepsEventAndPersistsAcrossInstances() async {
        let suite = makeSuite()
        defer { UserDefaults.standard.removePersistentDomain(forName: suite) }
        let failing = FakeTransport(outcomes: [.retry])
        let first = LiveClientEventRepository(transport: failing, suiteName: suite)

        first.reportVodCardClick(vodId: 1001, target: .detail, positionIndex: 1)
        await first.flush()
        XCTAssertEqual(first.pendingCount(), 1, "429/5xx/断网应留队重试")

        // 换一个能投递的实例读同一份 UserDefaults：队列必须已经落盘。
        let succeeding = FakeTransport(outcomes: [.delivered])
        let second = LiveClientEventRepository(transport: succeeding, suiteName: suite)
        await second.flush()
        XCTAssertEqual(second.pendingCount(), 0)
        let sent = await succeeding.sentFields()
        XCTAssertEqual(sent.first?["vod_id"], "1001")
    }

    func testInvalidEventIsDroppedSoQueueNeverStalls() async {
        let transport = FakeTransport(outcomes: [.drop])
        let repo = LiveClientEventRepository(transport: transport, suiteName: makeSuite())

        repo.reportVodCardClick(vodId: 7, target: .play, positionIndex: 3)
        await repo.flush()

        let sent = await transport.sentFields()
        XCTAssertEqual(sent.first?["target"], "play")
        XCTAssertEqual(repo.pendingCount(), 0, "其余 4xx 说明事件本身非法，应丢弃而不是堵住队列")
    }

    func testQueueIsBoundedAndDropsOldest() async {
        let transport = FakeTransport(outcomes: Array(repeating: .retry, count: 80))
        let repo = LiveClientEventRepository(transport: transport, suiteName: makeSuite())

        for index in 1...60 {
            repo.reportVodCardClick(vodId: 500 + index, target: .detail, positionIndex: index)
        }
        XCTAssertEqual(repo.pendingCount(), 50, "队列上限 50，超了丢最旧")
    }

    func testClearDropsPendingQueueAndItsPersistence() async {
        let suite = makeSuite()
        defer { UserDefaults.standard.removePersistentDomain(forName: suite) }
        let transport = FakeTransport(outcomes: Array(repeating: .retry, count: 10))
        let repo = LiveClientEventRepository(transport: transport, suiteName: suite)

        repo.reportVodCardClick(vodId: 952, target: .detail, positionIndex: 1)
        XCTAssertEqual(repo.pendingCount(), 1)

        repo.clear()
        XCTAssertEqual(repo.pendingCount(), 0)
        // 落盘的那份也要清掉，否则登出后重装/重启又把上一条事件捡回来。
        let reopened = LiveClientEventRepository(transport: transport, suiteName: suite)
        XCTAssertEqual(reopened.pendingCount(), 0)
    }
    func testIgnoresInvalidInputWithoutQueueing() async {
        let transport = FakeTransport(outcomes: [.delivered])
        let repo = LiveClientEventRepository(transport: transport, suiteName: makeSuite())

        repo.reportVodCardClick(vodId: 0, target: .detail, positionIndex: 1)
        repo.reportVodCardClick(vodId: 952, target: .detail, positionIndex: 0)
        await repo.flush()

        let sent = await transport.sentFields()
        XCTAssertTrue(sent.isEmpty)
        XCTAssertEqual(repo.pendingCount(), 0)
    }
}

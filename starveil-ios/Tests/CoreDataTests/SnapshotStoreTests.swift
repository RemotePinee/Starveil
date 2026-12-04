@testable import CoreModel
import Foundation
@testable import StarveilData
import XCTest

final class SnapshotStoreTests: XCTestCase {
    func testWriteReadAndGenerationGuardOnClearAll() async {
        let tempDir = FileManager.default.temporaryDirectory
            .appendingPathComponent("starveil_snapshot_test_\(UUID().uuidString)", isDirectory: true)
        defer { try? FileManager.default.removeItem(at: tempDir) }

        let store = SnapshotStore(directory: tempDir)
        let genBeforeLogout = await store.currentGeneration()
        let vod = VodSummary(id: 101, name: "先婚后爱", coverURL: "https://example.com/1.jpg", remarks: "24集", score: "8.6")

        await store.write(key: "home_featured", value: [vod], expectedGeneration: genBeforeLogout)
        let cached = await store.read(key: "home_featured", as: [VodSummary].self)
        XCTAssertEqual(cached, [vod])

        await store.clearAll()
        let afterClear = await store.read(key: "home_featured", as: [VodSummary].self)
        XCTAssertNil(afterClear)

        // 模拟登出前发出的请求迟到返回，应被 generation 拦截
        await store.write(key: "home_featured", value: [vod], expectedGeneration: genBeforeLogout)
        let blocked = await store.read(key: "home_featured", as: [VodSummary].self)
        XCTAssertNil(blocked)
    }
}

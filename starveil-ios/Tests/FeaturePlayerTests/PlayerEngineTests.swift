@testable import CoreHongguo
import CoreModel
@testable import FeaturePlayer
import XCTest

final class PlayerEngineTests: XCTestCase {
    func testLoopbackProxyDecryptSliceDecryptsOnlySampleRange() {
        let key: [UInt8] = Array(1...16)
        let iv: [UInt8] = [9, 8, 7, 6, 5, 4, 3, 2]
        let plaintext = Array("ClearHeader_EncryptedSampleBody_ClearTail".utf8)
        let sampleStart = 12
        let sampleLen = 19
        let encryptedSample = CencSampleDecryptor.decrypt(
            key: key,
            nonce: iv,
            cipher: Array(plaintext[sampleStart..<(sampleStart + sampleLen)])
        )
        var wireBytes = plaintext
        wireBytes.replaceSubrange(sampleStart..<(sampleStart + sampleLen), with: encryptedSample)

        let table = Mp4SampleTable(entries: [
            Mp4SampleEntry(fileOffset: 100 + UInt64(sampleStart), size: UInt32(sampleLen), iv: iv)
        ])
        let output = HongguoLoopbackProxy.decryptSlice(
            bytes: wireBytes,
            rangeStart: 100,
            key: key,
            table: table
        )
        XCTAssertEqual(output, plaintext)
    }

    func testRestrictedWebProbeRejectsUnsafeUrl() async {
        let probe = RestrictedWebProbe()
        let allowed = await probe.canAcceptProbe(for: "https://127.0.0.1/parse")
        XCTAssertFalse(allowed)
        let result = await probe.withSlot(urlString: "https://192.168.1.1/jx") { "bad" }
        XCTAssertNil(result)
    }

    func testDanmuLayoutAlignsWithAndroidCollisionAndFixedSlotRules() {
        let items = [
            DanmuItem(id: 1, timeSeconds: 1.0, type: DanmuItem.typeScroll, text: "官方", priority: 1),
            DanmuItem(id: 2, timeSeconds: 1.0, type: DanmuItem.typeScroll, text: "用户", priority: 0),
            DanmuItem(id: 3, timeSeconds: 1.0, type: DanmuItem.typeTop, text: "顶1"),
            DanmuItem(id: 4, timeSeconds: 2.0, type: DanmuItem.typeTop, text: "顶2被丢"),
            DanmuItem(id: 5, timeSeconds: 5.5, type: DanmuItem.typeTop, text: "顶3释放后")
        ]
        let laid = DanmuLayoutEngine.layout(items: items, laneCount: 1, speedPxPerSec: 200) { _ in 100 }
        let scrollTexts = laid.filter { $0.type == DanmuItem.typeScroll }.map(\.text)
        XCTAssertEqual(scrollTexts, ["用户"])
        let topTexts = laid.filter { $0.type == DanmuItem.typeTop }.map(\.text)
        XCTAssertEqual(topTexts, ["顶1", "顶3释放后"])
    }

    @MainActor
    func testDanmuPreferencesLinksHighLanesToFullArea() {
        let suite = "starveil.test.danmu.\(UUID().uuidString)"
        let defaults = UserDefaults(suiteName: suite) ?? .standard
        defer { defaults.removePersistentDomain(forName: suite) }

        let prefs = DanmuPreferences(defaults: defaults)
        XCTAssertEqual(prefs.laneCount, 3)
        XCTAssertFalse(prefs.areaFull)

        prefs.selectLaneCount(6)
        XCTAssertEqual(prefs.laneCount, 6)
        XCTAssertTrue(prefs.areaFull)

        prefs.selectArea(full: false)
        XCTAssertEqual(prefs.laneCount, 6)
        XCTAssertFalse(prefs.areaFull)
    }
}

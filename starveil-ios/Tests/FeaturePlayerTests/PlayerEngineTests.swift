import CoreCommon
@testable import CoreHongguo
import CoreModel
@testable import FeaturePlayer
import StarveilData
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

    func testHongguoStreamStoreCoalescesConcurrentPrepares() async throws {
        let store = HongguoStreamStore()
        let counter = AtomicCounter()
        let sampleURL = try XCTUnwrap(URL(string: "https://example.com/video.mp4"))

        let firstTask = store.getOrCreateInFlight(key: "7706_1") {
            counter.increment()
            try? await Task.sleep(for: .milliseconds(40))
            return PreparedHongguoStream(
                mainURL: sampleURL,
                key: Array(repeating: 0, count: 16),
                table: Mp4SampleTable(entries: []),
                headBytes: [0, 1, 2, 3],
                totalLength: 4,
                savedAt: Date()
            )
        }
        let secondTask = store.getOrCreateInFlight(key: "7706_1") {
            counter.increment()
            return nil
        }

        let resA = await firstTask.value
        let resB = await secondTask.value
        XCTAssertEqual(counter.value, 1)
        XCTAssertNotNil(resA)
        XCTAssertNotNil(resB)
        XCTAssertNotNil(store.freshStream(for: "7706_1"))
    }

    @MainActor
    func testShortplayViewModelDeactivateCancelsStaleLoad() async {
        let slowRepo = SlowFakeVodFeedRepository()
        let vm = ShortplayTheaterViewModel(vodRepository: slowRepo, playbackRepository: nil)
        let target = ShortplayTheaterTarget(vodId: 999, title: "测试短剧", coverURL: "")

        vm.activate(target: target)
        try? await Task.sleep(for: .milliseconds(20))
        vm.deactivate()
        try? await Task.sleep(for: .milliseconds(90))

        XCTAssertFalse(vm.isLoading)
        XCTAssertFalse(vm.isBuffering)
        XCTAssertFalse(vm.isPlaying)
        XCTAssertFalse(vm.hasVideoFrame)
        XCTAssertNil(vm.engine.player.currentItem)
        vm.stop()
    }

    @MainActor
    func testShortplayViewModelReattachesObserversAfterStopAndReactivate() async {
        let repo = SlowFakeVodFeedRepository()
        let vm = ShortplayTheaterViewModel(vodRepository: repo, playbackRepository: nil)
        let target = ShortplayTheaterTarget(vodId: 1001, title: "回切测试", coverURL: "")

        vm.stop()
        XCTAssertNil(vm.timeObserver)
        XCTAssertNil(vm.statusObserver)

        vm.activate(target: target)
        XCTAssertNotNil(vm.timeObserver)
        XCTAssertNotNil(vm.statusObserver)
        XCTAssertNotNil(vm.endObserver)
        XCTAssertNotNil(vm.failedEndObserver)
        vm.stop()
    }

    func testVodDetailDefaultPlaySourceSkipsRetiredEmptySource() {
        let retired = PlaySource(
            sid: 1,
            from: "retired",
            label: "退役线",
            needParse: false,
            parseURL: "",
            episodes: []
        )
        let active = PlaySource(
            sid: 2,
            from: "hongguo",
            label: "红果",
            needParse: false,
            parseURL: "",
            episodes: [EpisodeItem(nid: 1, name: "第1集", url: "https://example.com/1.mp4")]
        )
        let detail = VodDetail(
            id: 74480,
            name: "齐嘚隆咚锵",
            coverURL: "",
            remarks: "",
            year: "",
            area: "",
            score: "",
            blurb: "",
            typeName: "现言",
            sources: [retired, active]
        )
        XCTAssertEqual(detail.defaultPlaySource?.sid, 2)
        XCTAssertEqual(detail.defaultPlaySource?.episodes.count, 1)
    }

    @MainActor
    func testPlayerViewModelSpeedBoostRejectsIdleOrBufferingAndRestoresRate() {
        let vm = PlayerViewModel(repository: nil)
        defer { vm.stop() }

        XCTAssertFalse(vm.setTemporarySpeedBoost(true))
        XCTAssertEqual(vm.engine.player.defaultRate, 1.0)

        vm.isPlaying = true
        vm.isBuffering = true
        XCTAssertFalse(vm.setTemporarySpeedBoost(true))
        XCTAssertEqual(vm.engine.player.defaultRate, 1.0)

        vm.isBuffering = false
        vm.cycleSpeed()
        XCTAssertEqual(vm.playbackSpeed, 1.25)
        XCTAssertTrue(vm.setTemporarySpeedBoost(true))
        XCTAssertEqual(vm.engine.player.defaultRate, 2.0)

        XCTAssertFalse(vm.setTemporarySpeedBoost(false))
        XCTAssertEqual(vm.engine.player.defaultRate, 1.25)
    }

    @MainActor
    func testPlayerViewModelTogglePauseClearsBufferingState() {
        let vm = PlayerViewModel(repository: nil)
        defer { vm.stop() }

        vm.isBuffering = true
        vm.isPlaying = false
        vm.togglePlayPause()

        XCTAssertFalse(vm.isBuffering)
        XCTAssertFalse(vm.isPlaying)
    }
}

private final class AtomicCounter: @unchecked Sendable {
    private let lock = NSLock()
    private var storage = 0

    var value: Int {
        lock.lock()
        defer { lock.unlock() }
        return storage
    }

    func increment() {
        lock.lock()
        storage += 1
        lock.unlock()
    }
}

private struct SlowFakeVodFeedRepository: VodFeedRepository {
    func cachedHomeFeed() async -> HomeFeedPayload { HomeFeedPayload() }
    func fetchHomeFeed(modules: [String], typeId: Int) async -> AppResult<HomeFeedPayload> {
        .success(HomeFeedPayload())
    }

    func fetchDetail(vodId: Int) async -> AppResult<VodDetail> {
        try? await Task.sleep(for: .milliseconds(60))
        let source = PlaySource(
            sid: 1,
            from: "test",
            label: "测试线路",
            needParse: false,
            parseURL: "",
            episodes: [EpisodeItem(nid: 1, name: "第1集", url: "https://example.com/1.mp4")]
        )
        return .success(VodDetail(
            id: vodId,
            name: "测试短剧",
            coverURL: "",
            remarks: "",
            year: "",
            area: "",
            score: "",
            blurb: "",
            typeName: "短剧",
            sources: [source]
        ))
    }
}

@testable import CoreModel
import XCTest

final class CoreModelRulesTests: XCTestCase {
    func testParseHostPolicyRejectsEmptyLoopbackPrivateAndHttp() {
        XCTAssertFalse(ParseHostPolicy.permits(nil))
        XCTAssertFalse(ParseHostPolicy.permits(""))
        XCTAssertFalse(ParseHostPolicy.permits("https://localhost/parse"))
        XCTAssertFalse(ParseHostPolicy.permits("https://127.0.0.1:8080/a"))
        XCTAssertFalse(ParseHostPolicy.permits("https://[::1]/a"))
        XCTAssertFalse(ParseHostPolicy.permits("https://192.168.1.10/a"))
        XCTAssertFalse(ParseHostPolicy.permits("https://10.0.0.5/a"))
        XCTAssertFalse(ParseHostPolicy.permits("https://172.16.0.1/a"))
        XCTAssertTrue(ParseHostPolicy.permits("https://jiexi.example.com/?url=1"))
    }

    func testTrySeeRulesBoundaryCases() {
        XCTAssertEqual(TrySeeRules.access(status: 0), .free)
        XCTAssertEqual(TrySeeRules.access(status: 1), .needVIP)
        XCTAssertEqual(TrySeeRules.access(status: 2), .needPay)
        XCTAssertEqual(TrySeeRules.access(status: 99), .free)
        XCTAssertTrue(TrySeeRules.isExceeded(positionMs: 0, trySeeSeconds: 0))
        XCTAssertFalse(TrySeeRules.isExceeded(positionMs: 10_000, trySeeSeconds: 10))
        XCTAssertTrue(TrySeeRules.isExceeded(positionMs: 10_001, trySeeSeconds: 10))
    }

    func testParseRulesNormalizationAndBuildUrl() {
        XCTAssertNil(ParseRules.buildParseURL(template: "file:///etc/passwd", vodURL: "abc"))
        XCTAssertEqual(
            ParseRules.buildParseURL(template: "https://jx.example.com/api..json?url=", vodURL: "123"),
            "https://jx.example.com/api.json?url=123"
        )
        XCTAssertNil(ParseRules.normalizePlayURL("   "))
        XCTAssertEqual(ParseRules.normalizePlayURL("//cdn.example.com/a.m3u8"), "https://cdn.example.com/a.m3u8")
        XCTAssertTrue(ParseRules.isPlayableURL("https://example.com/stream", streamType: "dash"))
    }

    func testPlaybackMachineTransitionsToGatedWhenTrySeeExceeded() {
        let stream = PlayStream(videoURL: "https://cdn.example.com/1.m3u8")
        let gate = TrySeeGate(access: .needVIP, trySeeSeconds: 60)
        var phase = PlaybackMachine.reduce(state: .idle, intent: .startResolve)
        phase = PlaybackMachine.reduce(state: phase, intent: .resolved(stream))
        phase = PlaybackMachine.reduce(state: phase, intent: .readyToPlay)
        phase = PlaybackMachine.reduce(state: phase, intent: .progressUpdated(positionMs: 60_001, trySeeGate: gate))
        XCTAssertEqual(phase, .gated(gate))
    }
}

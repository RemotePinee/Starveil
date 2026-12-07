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
        XCTAssertFalse(ParseHostPolicy.permits("https://127.0.0.1#evil"))
        XCTAssertFalse(ParseHostPolicy.permits("https://[fe80::1]/a"))
        XCTAssertFalse(ParseHostPolicy.permits("https://[fc00::1]/a"))
        XCTAssertFalse(ParseHostPolicy.permits("https://[::ffff:127.0.0.1]/a"))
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
        XCTAssertNil(ParseRules.normalizePlayURL("file:///etc/passwd"))
        XCTAssertNil(ParseRules.normalizePlayURL("javascript:alert(1)"))
        XCTAssertEqual(ParseRules.normalizePlayURL("//cdn.example.com/a.m3u8"), "https://cdn.example.com/a.m3u8")
        XCTAssertTrue(ParseRules.isPlayableURL("https://example.com/stream", streamType: "dash"))
    }
}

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

    func testAppVersionUpdateRulesAndInstallURLBuilders() {
        let validIPA = AppVersion(
            code: 2,
            name: "1.1.0",
            url: "https://cdn.example.com/starveil.ipa",
            changelog: "第一条\n\n  第二条  ",
            installMode: .ipaSource,
            sourceURL: "https://api.example.com/api/v1.main/iosSource.json"
        )
        XCTAssertTrue(validIPA.isNewerThan(1))
        XCTAssertFalse(validIPA.isNewerThan(2))
        XCTAssertEqual(validIPA.changelogLines, ["第一条", "第二条"])

        let validOTA = AppVersion(
            code: 3,
            name: "1.2.0",
            url: "itms-services://?action=download-manifest&url=https://api.example.com/api/v1.main/iosManifest.plist",
            installMode: .ota
        )
        XCTAssertTrue(validOTA.isNewerThan(2))
        XCTAssertTrue(validOTA.isOTADirectInstall)

        let unsafeHTTP = AppVersion(code: 5, name: "2.0.0", url: "http://evil.example.com/a.ipa")
        XCTAssertFalse(unsafeHTTP.isNewerThan(1))
        let badOTA = AppVersion(code: 5, name: "2.0.0", url: "itms-services://?action=bad&url=http://evil.com/x")
        XCTAssertFalse(badOTA.isNewerThan(1))

        XCTAssertTrue(
            AppVersion.trollStoreInstallURL(for: validIPA.url)?.absoluteString
                .hasPrefix("apple-magnifier://install?url=https") == true
        )
        XCTAssertTrue(
            AppVersion.sideStoreSourceURL(for: validIPA.sourceURL)?.absoluteString
                .hasPrefix("sidestore://source?url=https") == true
        )
        XCTAssertTrue(
            AppVersion.altStoreSourceURL(for: validIPA.sourceURL)?.absoluteString
                .hasPrefix("altstore://source?url=https") == true
        )
        XCTAssertEqual(
            AppVersion.featherSourceURL(for: validIPA.sourceURL)?.absoluteString,
            "feather://source/https://api.example.com/api/v1.main/iosSource.json"
        )
    }

    func testAppVersionTrollStoreMarkerDetection() {
        let tmpContainer = FileManager.default.temporaryDirectory
            .appendingPathComponent("starveil_ts_test_\(UUID().uuidString)", isDirectory: true)
        let fakeApp = tmpContainer.appendingPathComponent("Starveil.app", isDirectory: true)
        defer { try? FileManager.default.removeItem(at: tmpContainer) }
        try? FileManager.default.createDirectory(at: fakeApp, withIntermediateDirectories: true)
        XCTAssertFalse(AppVersion.isInstalledViaTrollStore(bundleURL: fakeApp))
        FileManager.default.createFile(atPath: tmpContainer.appendingPathComponent("_TrollStore").path, contents: nil)
        XCTAssertTrue(AppVersion.isInstalledViaTrollStore(bundleURL: fakeApp))
    }

    func testShortplayConfigMatchingAndHistoryProgress() {
        let config = ShortplayConfig(
            typeId: 10,
            searchTypeId: 0,
            types: [ShortplayCategoryNode(id: 11, name: "红果漫剧")],
            tabs: [ShortplayCategoryNode(id: 12, name: "红果AI剧")],
            categories: [
                ShortplayCategoryNode(
                    id: 11,
                    name: "红果漫剧",
                    children: [ShortplayCategoryNode(id: 95, name: "剧情")]
                )
            ]
        )

        XCTAssertEqual(config.allTypeIds, Set([10, 11, 12, 95]))
        XCTAssertTrue(config.isShortplay(typeId: 95, typeName: "剧情"))
        XCTAssertTrue(config.isShortplay(typeParentName: "河马短剧"))
        // 正剧同名子分类（如「剧情」但 type_id 不在短剧配置中）绝不能被误判为短剧
        XCTAssertFalse(config.isShortplay(typeId: 6, typeName: "剧情", typeParentName: "连续剧"))
        XCTAssertFalse(config.isShortplay(typeId: 0, typeName: "剧情"))
        XCTAssertFalse(ShortplayConfig.empty.isShortplay(typeId: 2, typeName: "电影"))
        XCTAssertTrue(ShortplayConfig.empty.isShortplay(typeName: "精选短剧"))

        let continueItem = ContinueWatchingItem(
            vodId: 3, vodName: "C", coverURL: "portrait.jpg", episodeIndex: 0, progressSeconds: 10
        )
        XCTAssertEqual(continueItem.landscapeCoverURL, "portrait.jpg")

        let zero = UserHistoryItem(
            vodId: 1, vodName: "A", vodPic: "", typeName: "",
            sourceIndex: 0, episodeIndex: 0, progressSec: 0, updatedAt: 0
        )
        let mid = UserHistoryItem(
            vodId: 2, vodName: "B", vodPic: "", typeName: "",
            sourceIndex: 0, episodeIndex: 2, progressSec: 750, updatedAt: 0
        )
        XCTAssertEqual(zero.estimatedProgressRatio, 0)
        XCTAssertEqual(mid.estimatedProgressRatio, 0.5, accuracy: 0.001)
    }
}

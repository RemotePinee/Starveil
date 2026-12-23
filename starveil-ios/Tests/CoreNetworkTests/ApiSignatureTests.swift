@testable import CoreNetwork
import Foundation
import XCTest

final class ApiSignatureTests: XCTestCase {
    func testHmacSha256MatchesGoAndAndroidCrossPlatformVector() {
        // 必须与 Go `starveil-server/internal/transport/signature_test.go` 及 Android `ApiSignatureTest.kt` 逐字一致
        let expected = "94da044dfb0153fb24c43a94982f4c310bdddc2cadaf0542fd611a6282ead1d6"
        let got = ApiSignature(secret: "test-secret").sign(
            method: "GET",
            path: "/api/v1.vod",
            epochSeconds: 1_700_000_000
        )
        XCTAssertEqual(got.apiKey, expected)
        XCTAssertEqual(got.keyTime, "1700000000")
    }

    func testMethodCaseIsNormalizedAndTamperingChangesDigest() {
        let signer = ApiSignature(secret: "test-secret")
        let base = signer.sign(method: "GET", path: "/api/v1.vod", epochSeconds: 1_700_000_000)
        let lower = signer.sign(method: "get", path: "/api/v1.vod", epochSeconds: 1_700_000_000)
        XCTAssertEqual(base.apiKey, lower.apiKey)

        let postSig = signer.sign(method: "POST", path: "/api/v1.vod", epochSeconds: 1_700_000_000)
        let detailSig = signer.sign(method: "GET", path: "/api/v1.user/detail", epochSeconds: 1_700_000_000)
        let nextSecSig = signer.sign(method: "GET", path: "/api/v1.vod", epochSeconds: 1_700_000_001)
        let otherSecretSig = ApiSignature(secret: "other-secret").sign(
            method: "GET",
            path: "/api/v1.vod",
            epochSeconds: 1_700_000_000
        )
        XCTAssertNotEqual(base.apiKey, postSig.apiKey)
        XCTAssertNotEqual(base.apiKey, detailSig.apiKey)
        XCTAssertNotEqual(base.apiKey, nextSecSig.apiKey)
        XCTAssertNotEqual(base.apiKey, otherSecretSig.apiKey)
    }

    func testEmptySecretReturnsEmptyDigestWithoutThrowing() {
        let sig = ApiSignature(secret: "   ").sign(
            method: "GET",
            path: "/api/v1.vod",
            epochSeconds: 1_700_000_000
        )
        XCTAssertEqual(sig.apiKey, "")
        XCTAssertEqual(sig.keyTime, "1700000000")
    }

    func testApiClientInjectsValidHmacQueryParamsAndAvoidsDuplicates() async throws {
        let signer = ApiSignature(secret: "test-secret")
        let baseURL = try XCTUnwrap(URL(string: "https://api.example.com"))
        let client = ApiClient(baseURL: baseURL, signature: signer)

        let req = await client.buildRequest(
            path: ApiPaths.vodList,
            method: "GET",
            query: [URLQueryItem(name: "type", value: "1")],
            body: nil
        )
        let finalURL = try XCTUnwrap(req?.url)
        let comps = try XCTUnwrap(URLComponents(url: finalURL, resolvingAgainstBaseURL: false))
        let items = comps.queryItems ?? []
        let apiKey = items.first(where: { $0.name == "apikey" })?.value
        let keyTime = items.first(where: { $0.name == "keytime" })?.value
        XCTAssertEqual(items.first(where: { $0.name == "type" })?.value, "1")
        let ts = try XCTUnwrap(keyTime.flatMap(Int64.init))
        let expected = signer.sign(method: "GET", path: "/api/v1.vod", epochSeconds: ts)
        XCTAssertEqual(apiKey, expected.apiKey)
        XCTAssertEqual(apiKey?.count, 64)

        let preSigned = await client.buildRequest(
            path: ApiPaths.vodList,
            method: "GET",
            query: [
                URLQueryItem(name: "apikey", value: "custom"),
                URLQueryItem(name: "keytime", value: "123")
            ],
            body: nil
        )
        let preSignedComps = try XCTUnwrap(
            preSigned?.url.flatMap { URLComponents(url: $0, resolvingAgainstBaseURL: false) }
        )
        XCTAssertEqual(preSignedComps.queryItems?.filter { $0.name == "apikey" }.count, 1)
        XCTAssertEqual(preSignedComps.queryItems?.filter { $0.name == "keytime" }.count, 1)
    }
}

@testable import CoreHongguo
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
}

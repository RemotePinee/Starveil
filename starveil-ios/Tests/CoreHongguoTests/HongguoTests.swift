@testable import CoreHongguo
import XCTest

final class HongguoTests: XCTestCase {
    func testSpadeKeyDerivesExpected16ByteKey() {
        let sample = "krwcy0yMBcFVti37Y7ce51KuGtVLrDb9SYQH/nuHKsh7sTOzsw=="
        let derived = SpadeKey.derive(sample)
        let hex = derived?.map { String(format: "%02x", $0) }.joined()
        XCTAssertEqual(hex, "3a91268aa665e8331d9be9fb6bca867c")
        XCTAssertNil(SpadeKey.derive(nil))
        XCTAssertNil(SpadeKey.derive("short"))
    }

    func testCencSampleDecryptorSupportsArbitraryOffsetRoundtrip() {
        let key: [UInt8] = Array(0..<16)
        let nonce: [UInt8] = [1, 2, 3, 4, 5, 6, 7, 8]
        let plaintext = Array("StarveilHongguoCencSamplePayload123456".utf8)
        let cipher = CencSampleDecryptor.decrypt(key: key, nonce: nonce, cipher: plaintext)
        XCTAssertNotEqual(cipher, plaintext)

        let fullDecrypted = CencSampleDecryptor.decrypt(key: key, nonce: nonce, cipher: cipher)
        XCTAssertEqual(fullDecrypted, plaintext)

        // 验证第 18 字节起的随机偏移解密（block = 1, skip = 2）
        let sliceStart = CencSampleDecryptor.StartOffset(block: 1, skip: 2)
        let sliceCipher = Array(cipher[18...])
        let sliceDecrypted = CencSampleDecryptor.decrypt(
            key: key,
            nonce: nonce,
            cipher: sliceCipher,
            start: sliceStart
        )
        XCTAssertEqual(sliceDecrypted, Array(plaintext[18...]))
    }

    func testMp4SampleTableFindsOverlappingRange() {
        let table = Mp4SampleTable(entries: [
            Mp4SampleEntry(fileOffset: 100, size: 50, iv: [0, 0, 0, 0, 0, 0, 0, 1]),
            Mp4SampleEntry(fileOffset: 150, size: 50, iv: [0, 0, 0, 0, 0, 0, 0, 2]),
            Mp4SampleEntry(fileOffset: 200, size: 50, iv: [0, 0, 0, 0, 0, 0, 0, 3])
        ])
        let hits = table.overlappingSamples(rangeStart: 130, rangeEnd: 170)
        XCTAssertEqual(hits.count, 2)
        XCTAssertEqual(hits.first?.fileOffset, 100)
        XCTAssertEqual(hits.last?.fileOffset, 150)
    }

    func testMp4SampleTableSafelyHandlesMalformedOversizedCounts() {
        // 构造带超大 sampleCount (0x7FFF_FFFF) 的畸形 stsz / stco 盒，验证不会触发越界或 OOM
        var malformed: [UInt8] = []
        // moov box (size = 64)
        malformed += [0x00, 0x00, 0x00, 0x40] + Array("moov".utf8)
        // trak box (size = 56)
        malformed += [0x00, 0x00, 0x00, 0x38] + Array("trak".utf8)
        // mdia -> minf -> stbl omitted, test direct malformed stsz inside stbl (size = 48)
        malformed += [0x00, 0x00, 0x00, 0x30] + Array("stbl".utf8)
        // stsz box (size = 40, sampleSize = 0, sampleCount = 0x7FFFFFFF)
        malformed += [0x00, 0x00, 0x00, 0x28] + Array("stsz".utf8)
        malformed += [0x00, 0x00, 0x00, 0x00] // version/flags
        malformed += [0x00, 0x00, 0x00, 0x00] // default sample size = 0
        malformed += [0x7F, 0xFF, 0xFF, 0xFF] // malicious huge count
        malformed += Array(repeating: 0x00, count: 20)

        let parsed = Mp4SampleTable.parse(malformed)
        XCTAssertNil(parsed)
    }
}

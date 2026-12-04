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
}

import CommonCrypto
import Foundation

/// CENC（ISO 23001-7）AES-128-CTR 按需随机偏移解密器。
public enum CencSampleDecryptor {
    public struct StartOffset: Sendable, Equatable {
        public let block: UInt64
        public let skip: Int

        public init(block: UInt64 = 0, skip: Int = 0) {
            self.block = block
            self.skip = skip
        }
    }

    /// 从任意块/字节偏移解密密文切片。
    public static func decrypt(
        key: [UInt8],
        nonce: [UInt8],
        cipher: [UInt8],
        start: StartOffset = StartOffset()
    ) -> [UInt8] {
        guard !cipher.isEmpty, key.count == kCCKeySizeAES128, nonce.count >= 8 else {
            return cipher
        }
        let blockCount = (start.skip + cipher.count + 15) / 16
        let counters = buildCounters(nonce: nonce, startBlock: start.block, count: blockCount)
        guard let keystream = aes128ECBEncrypt(key: key, input: counters) else {
            return cipher
        }
        var output = cipher
        for idx in output.indices {
            output[idx] ^= keystream[start.skip + idx]
        }
        return output
    }

    private static func buildCounters(nonce: [UInt8], startBlock: UInt64, count: Int) -> [UInt8] {
        var counters = [UInt8](repeating: 0, count: count * 16)
        for idx in 0..<count {
            let base = idx * 16
            for nIdx in 0..<8 {
                counters[base + nIdx] = nonce[nIdx]
            }
            var bigEndianCounter = (startBlock + UInt64(idx)).bigEndian
            withUnsafeBytes(of: &bigEndianCounter) { raw in
                for cIdx in 0..<8 {
                    counters[base + 8 + cIdx] = raw[cIdx]
                }
            }
        }
        return counters
    }

    private static func aes128ECBEncrypt(key: [UInt8], input: [UInt8]) -> [UInt8]? {
        var out = [UInt8](repeating: 0, count: input.count + kCCBlockSizeAES128)
        var numBytesEncrypted = 0
        let status = CCCrypt(
            CCOperation(kCCEncrypt),
            CCAlgorithm(kCCAlgorithmAES128),
            CCOptions(kCCOptionECBMode),
            key,
            key.count,
            nil,
            input,
            input.count,
            &out,
            out.count,
            &numBytesEncrypted
        )
        guard status == kCCSuccess else {
            return nil
        }
        return Array(out.prefix(input.count))
    }
}

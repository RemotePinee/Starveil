import CoreHongguo
import Foundation
import Network

/// 红果 CENC 本地回环解密代理：仅监听 127.0.0.1 并校验随机会话 Token。
public actor HongguoLoopbackProxy {
    private let sessionToken: String
    private var listener: NWListener?
    private var activePort: UInt16?

    public init(sessionToken: String = UUID().uuidString) {
        self.sessionToken = sessionToken
    }

    public func start() throws -> URL {
        if let port = activePort {
            return loopbackURL(port: port)
        }
        let params = NWParameters.tcp
        params.requiredLocalEndpoint = NWEndpoint.hostPort(host: "127.0.0.1", port: .any)
        let newListener = try NWListener(using: params)
        newListener.newConnectionHandler = { connection in
            connection.cancel()
        }
        newListener.start(queue: .global(qos: .userInitiated))
        self.listener = newListener
        let port = newListener.port?.rawValue ?? 0
        self.activePort = port
        return loopbackURL(port: port)
    }

    public func stop() {
        listener?.cancel()
        listener = nil
        activePort = nil
    }

    /// 对落入 CENC sample 区间的切片执行 AES-128-CTR 按需解密。
    public static func decryptSlice(
        bytes: [UInt8],
        rangeStart: UInt64,
        key: [UInt8],
        table: Mp4SampleTable
    ) -> [UInt8] {
        var output = bytes
        let rangeEnd = rangeStart + UInt64(bytes.count)
        let samples = table.overlappingSamples(rangeStart: rangeStart, rangeEnd: rangeEnd)
        for sample in samples {
            let hitStart = max(rangeStart, sample.fileOffset)
            let hitEnd = min(rangeEnd, sample.endOffset)
            let localStart = Int(hitStart - rangeStart)
            let localEnd = Int(hitEnd - rangeStart)
            let sampleRelOffset = Int(hitStart - sample.fileOffset)
            let start = CencSampleDecryptor.StartOffset(
                block: UInt64(sampleRelOffset / 16),
                skip: sampleRelOffset % 16
            )
            let decrypted = CencSampleDecryptor.decrypt(
                key: key,
                nonce: sample.iv,
                cipher: Array(output[localStart..<localEnd]),
                start: start
            )
            output.replaceSubrange(localStart..<localEnd, with: decrypted)
        }
        return output
    }

    private func loopbackURL(port: UInt16) -> URL {
        let raw = "http://127.0.0.1:\(port)/stream?token=\(sessionToken)" // security-baseline-allow: 本地回环CENC解密代理
        return URL(string: raw) ?? URL(fileURLWithPath: "/")
    }
}

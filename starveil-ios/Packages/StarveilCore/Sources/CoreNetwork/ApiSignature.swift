import CryptoKit
import Foundation

/// 客户端 `/api/` 接口 HMAC-SHA256 签名生成器。
///
/// 与服务端 `transport.SignRequest` 及 Android `ApiSignature` 保持逐字节一致：
/// - 规范串：`<keytime>\n<UPPERCASE_METHOD>\n<PATH>`
/// - 摘要：`hex(HMAC-SHA256(secret, canonical))`（64 位小写十六进制）
/// - 空密钥返回空串（不抛异常），由服务端 `SignatureGate` fail-closed 403 拒绝。
public struct ApiSignature: Sendable {
    public struct SignedParams: Sendable, Equatable {
        public let apiKey: String
        public let keyTime: String

        public init(apiKey: String, keyTime: String) {
            self.apiKey = apiKey
            self.keyTime = keyTime
        }
    }

    private let secret: String

    public init(secret: String) {
        self.secret = secret.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    public var isConfigured: Bool { !secret.isEmpty }

    public func sign(
        method: String,
        path: String,
        epochSeconds: Int64 = Int64(Date().timeIntervalSince1970)
    ) -> SignedParams {
        let canonical = "\(epochSeconds)\n\(method.uppercased())\n\(path)"
        return SignedParams(
            apiKey: Self.hmacSHA256Hex(secret: secret, payload: canonical),
            keyTime: String(epochSeconds)
        )
    }

    private static func hmacSHA256Hex(secret: String, payload: String) -> String {
        let keyData = Data(secret.utf8)
        guard !keyData.isEmpty else { return "" }
        let key = SymmetricKey(data: keyData)
        let mac = HMAC<SHA256>.authenticationCode(for: Data(payload.utf8), using: key)
        return mac.map { String(format: "%02x", $0) }.joined()
    }
}

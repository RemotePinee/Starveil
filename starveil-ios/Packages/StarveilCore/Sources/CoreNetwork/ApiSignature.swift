import CryptoKit
import Foundation

/// 接口签名参数生成：md5(year:hour:year:minute:secret)。
/// 后端不校验 apikey/keytime，勿作为安全机制，仅兼容既有契约。
public struct ApiSignature: Sendable {
    public struct Signature: Sendable, Equatable {
        public let apiKey: String
        public let keyTime: String
    }

    private let secret: String

    public init(secret: String) {
        self.secret = secret
    }

    public func current() -> Signature {
        at(epochSeconds: Int64(Date().timeIntervalSince1970))
    }

    public func at(epochSeconds: Int64, timeZone: TimeZone = .current) -> Signature {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = timeZone
        let date = Date(timeIntervalSince1970: TimeInterval(epochSeconds))
        let components = calendar.dateComponents([.year, .hour, .minute], from: date)
        let year = components.year ?? 1970
        let hour = String(format: "%02d", components.hour ?? 0)
        let minute = String(format: "%02d", components.minute ?? 0)
        let raw = "\(year):\(hour):\(year):\(minute):\(secret)"
        return Signature(apiKey: md5Hex(raw), keyTime: String(epochSeconds))
    }

    private func md5Hex(_ input: String) -> String {
        let digest = Insecure.MD5.hash(data: Data(input.utf8))
        return digest.map { String(format: "%02x", $0) }.joined()
    }
}

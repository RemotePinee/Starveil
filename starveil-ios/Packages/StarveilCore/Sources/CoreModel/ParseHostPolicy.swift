import CoreCommon
import Foundation

/// 解析页与支付跳转域名准入策略：只放行 HTTPS 公网地址，拒绝回环与私网 IP。
public enum ParseHostPolicy {
    private static let loopbackHosts: Set<String> = ["localhost", "127.0.0.1", "::1", "0.0.0.0"]
    private static let privateFirstOctets: Set<Int> = [0, 10, 127]

    /// 判断 URL 是否允许进入受限 WebView 或外部安全容器。
    public static func permits(_ url: String?) -> Bool {
        let raw = url?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        guard raw.lowercased().hasPrefix("https://") else {
            return false
        }
        let host = hostOf(raw).lowercased()
        return !host.isEmpty && !loopbackHosts.contains(host) && !isPrivateAddress(host)
    }

    private static func hostOf(_ url: String) -> String {
        guard let schemeRange = url.range(of: "://") else {
            return ""
        }
        let afterScheme = url[schemeRange.upperBound...]
        let authority = afterScheme.prefix { $0 != "/" && $0 != "?" && $0 != "#" }
        let withoutUserInfo = authority.split(separator: "@").last ?? ""
        if withoutUserInfo.hasPrefix("[") {
            return String(withoutUserInfo.dropFirst().prefix { $0 != "]" })
        }
        return String(withoutUserInfo.prefix { $0 != ":" })
    }

    private static func isPrivateAddress(_ host: String) -> Bool {
        if isPrivateIPv6(host) {
            return true
        }
        return isPrivateIPv4(host)
    }

    private static func isPrivateIPv6(_ host: String) -> Bool {
        guard host.contains(":") else { return false }
        let lower = host.lowercased()
        if lower == "::" || lower == "::1" || lower.hasPrefix("fc") || lower.hasPrefix("fd")
            || lower.hasPrefix("fe8") || lower.hasPrefix("fe9") || lower.hasPrefix("fea") || lower.hasPrefix("feb") {
            return true
        }
        if lower.hasPrefix("::ffff:") {
            let mapped = String(lower.dropFirst("::ffff:".count))
            return isPrivateIPv4(mapped)
        }
        return false
    }

    private static func isPrivateIPv4(_ host: String) -> Bool {
        let parts = host.split(separator: ".", omittingEmptySubsequences: false)
        guard parts.count == 4 else {
            return false
        }
        let numbers = parts.compactMap { Int($0) }
        guard numbers.count == 4, numbers.allSatisfy({ (0...255).contains($0) }) else {
            return false
        }
        let first = numbers[0]
        let second = numbers[1]
        if privateFirstOctets.contains(first) {
            return true
        }
        if (first == 192 && second == 168) || (first == 169 && second == 254) {
            return true
        }
        return first == 172 && (16...31).contains(second)
    }
}

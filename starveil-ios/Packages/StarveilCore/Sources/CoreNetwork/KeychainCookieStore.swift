import Foundation
import Security

/// Cookie 持久化与注入：对齐 StarveilCookieJar（仅 ASCII、30 天恢复 TTL、Keychain 存储）。
public actor KeychainCookieStore {
    private static let defaultTTLSeconds: TimeInterval = 30 * 24 * 60 * 60

    private let service: String
    private let account: String
    private var cookies: [String: StoredCookie] = [:]
    private var isLoaded = false

    private struct StoredCookie: Codable, Sendable {
        let name: String
        let value: String
        let domain: String
        let expiresAt: TimeInterval
    }

    public init(service: String = "com.starveil.ios.cookies", account: String = "session") {
        self.service = service
        self.account = account
    }

    private func ensureLoaded() {
        guard !isLoaded else { return }
        isLoaded = true
        cookies = Self.loadFromKeychain(service: service, account: account)
    }

    /// 过滤非 ASCII 字符，防止 HTTP Header 编码异常。
    public static func isASCII(_ value: String) -> Bool {
        value.unicodeScalars.allSatisfy { $0.value >= 0x20 && $0.value <= 0x7E }
    }

    public func saveResponseCookies(headers: [AnyHashable: Any], url: URL) {
        ensureLoaded()
        var normalizedHeaders: [String: String] = [:]
        for (rawKey, rawVal) in headers {
            guard let key = rawKey as? String, let val = rawVal as? String else { continue }
            if key.caseInsensitiveCompare("Set-Cookie") == .orderedSame {
                if let existing = normalizedHeaders["Set-Cookie"], !existing.isEmpty {
                    normalizedHeaders["Set-Cookie"] = existing + ", " + val
                } else {
                    normalizedHeaders["Set-Cookie"] = val
                }
            } else {
                normalizedHeaders[key] = val
            }
        }
        let parsed = HTTPCookie.cookies(withResponseHeaderFields: normalizedHeaders, for: url)
        guard !parsed.isEmpty else { return }
        let now = Date().timeIntervalSince1970
        var didChange = false
        for cookie in parsed where Self.isASCII(cookie.value) {
            let expiry = cookie.expiresDate?.timeIntervalSince1970 ?? (now + Self.defaultTTLSeconds)
            cookies[cookie.name] = StoredCookie(
                name: cookie.name,
                value: cookie.value,
                domain: cookie.domain.isEmpty ? (url.host ?? "") : cookie.domain,
                expiresAt: expiry
            )
            didChange = true
        }
        if didChange {
            Self.saveToKeychain(cookies, service: service, account: account)
        }
    }

    public func cookieHeader(for host: String?) -> String? {
        ensureLoaded()
        let now = Date().timeIntervalSince1970
        let active = cookies.values.filter { cookie in
            cookie.expiresAt > now && (host == nil || hostMatches(cookie.domain, host: host ?? ""))
        }
        guard !active.isEmpty else {
            return nil
        }
        return active.sorted { $0.name < $1.name }
            .map { "\($0.name)=\($0.value)" }
            .joined(separator: "; ")
    }

    /// 登录判定：后端不发 token，会话就是 `user_id` cookie（对齐安卓 `Session.isLoggedIn`）。
    /// 只认未过期的 cookie；过期即游客，交给冷启动的静默设备登录重新建会话。
    /// 后端会给同名 cookie 加后缀，这里按前缀取最长匹配，和安卓一致。
    public func loginUserID() -> String? {
        ensureLoaded()
        let now = Date().timeIntervalSince1970
        let matched = cookies.values
            .filter { $0.name.hasPrefix("user_id") && $0.expiresAt > now }
            .max { $0.name.count < $1.name.count }
        let value = matched?.value.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        return value.isEmpty ? nil : value
    }

    public func clearAll() {
        isLoaded = true
        cookies.removeAll()
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecAttrAccount as String: account
        ]
        SecItemDelete(query as CFDictionary)
        // 同步清理系统共享 Cookie 存储，防止历史遗留 Cookie 在退出后自动复活会话。
        HTTPCookieStorage.shared.cookies?.forEach { HTTPCookieStorage.shared.deleteCookie($0) }
    }

    private func hostMatches(_ domain: String, host: String) -> Bool {
        let cleanDomain = domain.trimmingCharacters(in: CharacterSet(charactersIn: ".")).lowercased()
        let cleanHost = host.lowercased()
        return cleanDomain.isEmpty || cleanHost == cleanDomain || cleanHost.hasSuffix(".\(cleanDomain)")
    }

    private static func loadFromKeychain(service: String, account: String) -> [String: StoredCookie] {
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecAttrAccount as String: account,
            kSecReturnData as String: true,
            kSecMatchLimit as String: kSecMatchLimitOne
        ]
        var item: CFTypeRef?
        let status = SecItemCopyMatching(query as CFDictionary, &item)
        guard status == errSecSuccess, let data = item as? Data,
              let decoded = try? JSONDecoder().decode([String: StoredCookie].self, from: data) else {
            return [:]
        }
        return decoded
    }

    private static func saveToKeychain(_ cookies: [String: StoredCookie], service: String, account: String) {
        guard let data = try? JSONEncoder().encode(cookies) else {
            return
        }
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecAttrAccount as String: account
        ]
        let attributes: [String: Any] = [
            kSecValueData as String: data,
            kSecAttrAccessible as String: kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly
        ]
        let updateStatus = SecItemUpdate(query as CFDictionary, attributes as CFDictionary)
        if updateStatus == errSecItemNotFound {
            var newItem = query
            newItem.merge(attributes) { _, rhs in rhs }
            SecItemAdd(newItem as CFDictionary, nil)
        }
    }
}

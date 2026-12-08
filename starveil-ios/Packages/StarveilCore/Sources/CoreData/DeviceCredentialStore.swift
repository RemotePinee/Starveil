import Foundation
import Security

/// 设备账号（RDA）凭据存储：32 字节随机 hex `device_token` + 稳定恢复锚，落盘本机专用 Keychain。
public enum DeviceCredentialStore {
    private static let service = "com.starveil.ios.device"
    private static let tokenAccount = "device_token"
    private static let recoveryAccount = "recovery_anchor"
    private static let legacyDefaultsKey = "starveil_device_token"
    private static let silentSuppressedKey = "starveil_device_silent_suppressed"
    private static let tokenByteCount = 32

    /// 用户主动退出登录后置位：冷启动不再静默设备登录（对齐安卓 `DeviceCredentialStore.isSuppressed`）。
    public static var isSilentSignInSuppressed: Bool {
        UserDefaults.standard.bool(forKey: silentSuppressedKey)
    }

    public static func suppressSilentSignIn() {
        UserDefaults.standard.set(true, forKey: silentSuppressedKey)
    }

    /// 任意方式手动登录成功后解除压制。
    public static func clearSilentSignInSuppression() {
        UserDefaults.standard.removeObject(forKey: silentSuppressedKey)
    }

    private enum KeychainReadResult {
        case found(String)
        case notFound
        case unavailable
    }

    /// 读取已有设备凭据；仅在确认不存在（`errSecItemNotFound`）时生成 32 字节随机 64 位 hex 并落盘 Keychain。
    public static func loadOrCreateToken() -> String {
        switch readKeychain(account: tokenAccount) {
        case let .found(existing) where !existing.isEmpty:
            return existing
        case .unavailable:
            // 锁屏/临时不可读时绝不覆盖已有 Keychain 凭据，生成临时 token 交由服务端通过 recovery 锚点识别。
            return generateRandomHex(byteCount: tokenByteCount)
        case .found, .notFound:
            break
        }
        if let legacy = UserDefaults.standard.string(forKey: legacyDefaultsKey),
           legacy.count >= tokenByteCount {
            if saveKeychain(legacy, account: tokenAccount) {
                UserDefaults.standard.removeObject(forKey: legacyDefaultsKey)
            }
            return legacy
        }
        let fresh = generateRandomHex(byteCount: tokenByteCount)
        _ = saveKeychain(fresh, account: tokenAccount)
        return fresh
    }

    /// 持久化服务端返回的设备凭据（恢复场景下服务端可能换发新 token）。
    public static func saveToken(_ token: String) {
        let trimmed = token.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return }
        _ = saveKeychain(trimmed, account: tokenAccount)
    }

    /// 设备恢复锚：优先使用 IDFV，缺失时回退到本地持久化 UUID。
    public static func recoveryAnchor(vendorId: String?) -> String {
        if let vendorId, !vendorId.isEmpty {
            return vendorId
        }
        if case let .found(stored) = readKeychain(account: recoveryAccount), !stored.isEmpty {
            return stored
        }
        let fallback = UUID().uuidString
        _ = saveKeychain(fallback, account: recoveryAccount)
        return fallback
    }

    static func generateRandomHex(byteCount: Int) -> String {
        var bytes = [UInt8](repeating: 0, count: byteCount)
        let status = SecRandomCopyBytes(kSecRandomDefault, bytes.count, &bytes)
        if status == errSecSuccess {
            return bytes.map { String(format: "%02x", $0) }.joined()
        }
        return (UUID().uuidString + UUID().uuidString)
            .replacingOccurrences(of: "-", with: "")
            .lowercased()
    }

    private static func readKeychain(account: String) -> KeychainReadResult {
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecAttrAccount as String: account,
            kSecReturnData as String: true,
            kSecMatchLimit as String: kSecMatchLimitOne
        ]
        var item: CFTypeRef?
        let status = SecItemCopyMatching(query as CFDictionary, &item)
        if status == errSecItemNotFound {
            return .notFound
        }
        guard status == errSecSuccess, let data = item as? Data,
              let value = String(data: data, encoding: .utf8) else {
            return .unavailable
        }
        return .found(value)
    }

    @discardableResult
    private static func saveKeychain(_ value: String, account: String) -> Bool {
        guard let data = value.data(using: .utf8) else { return false }
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecAttrAccount as String: account
        ]
        let attributes: [String: Any] = [
            kSecValueData as String: data,
            kSecAttrAccessible as String: kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly
        ]
        let updated = SecItemUpdate(query as CFDictionary, attributes as CFDictionary)
        if updated == errSecSuccess { return true }
        if updated == errSecItemNotFound {
            var addQuery = query
            addQuery.merge(attributes) { _, rhs in rhs }
            return SecItemAdd(addQuery as CFDictionary, nil) == errSecSuccess
        }
        return false
    }
}

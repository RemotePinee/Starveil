import Foundation
import Security

/// 设备账号（RDA）凭据存储：32 字节随机 hex `device_token` + 稳定恢复锚，落盘 Keychain。
public enum DeviceCredentialStore {
    private static let service = "com.starveil.ios.device"
    private static let tokenAccount = "device_token"
    private static let recoveryAccount = "recovery_anchor"
    private static let legacyDefaultsKey = "starveil_device_token"
    private static let tokenByteCount = 32

    /// 读取已有设备凭据；首次调用生成 32 字节随机 64 位 hex 并落盘 Keychain。
    public static func loadOrCreateToken() -> String {
        if let existing = readKeychain(account: tokenAccount), !existing.isEmpty {
            return existing
        }
        if let legacy = UserDefaults.standard.string(forKey: legacyDefaultsKey),
           legacy.count >= tokenByteCount {
            saveKeychain(legacy, account: tokenAccount)
            return legacy
        }
        let fresh = generateRandomHex(byteCount: tokenByteCount)
        saveKeychain(fresh, account: tokenAccount)
        return fresh
    }

    /// 持久化服务端返回的设备凭据（恢复场景下服务端可能换发新 token）。
    public static func saveToken(_ token: String) {
        let trimmed = token.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return }
        saveKeychain(trimmed, account: tokenAccount)
    }

    /// 设备恢复锚：优先使用 IDFV，缺失时回退到本地持久化 UUID。
    public static func recoveryAnchor(vendorId: String?) -> String {
        if let vendorId, !vendorId.isEmpty {
            return vendorId
        }
        if let stored = readKeychain(account: recoveryAccount), !stored.isEmpty {
            return stored
        }
        let fallback = UUID().uuidString
        saveKeychain(fallback, account: recoveryAccount)
        return fallback
    }

    private static func generateRandomHex(byteCount: Int) -> String {
        var bytes = [UInt8](repeating: 0, count: byteCount)
        let status = SecRandomCopyBytes(kSecRandomDefault, bytes.count, &bytes)
        if status == errSecSuccess {
            return bytes.map { String(format: "%02x", $0) }.joined()
        }
        return (UUID().uuidString + UUID().uuidString)
            .replacingOccurrences(of: "-", with: "")
            .lowercased()
    }

    private static func readKeychain(account: String) -> String? {
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecAttrAccount as String: account,
            kSecReturnData as String: true,
            kSecMatchLimit as String: kSecMatchLimitOne
        ]
        var item: CFTypeRef?
        let status = SecItemCopyMatching(query as CFDictionary, &item)
        guard status == errSecSuccess, let data = item as? Data else {
            return nil
        }
        return String(data: data, encoding: .utf8)
    }

    private static func saveKeychain(_ value: String, account: String) {
        guard let data = value.data(using: .utf8) else { return }
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecAttrAccount as String: account
        ]
        let attributes: [String: Any] = [kSecValueData as String: data]
        let updated = SecItemUpdate(query as CFDictionary, attributes as CFDictionary)
        if updated == errSecItemNotFound {
            var addQuery = query
            addQuery[kSecValueData as String] = data
            SecItemAdd(addQuery as CFDictionary, nil)
        }
    }
}

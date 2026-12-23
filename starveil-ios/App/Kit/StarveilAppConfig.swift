import CoreCommon
import Foundation

/// 应用启动期配置解析，校验编译期注入的 API 基址与 HMAC-SHA256 接口签名密钥。
public struct StarveilAppConfig: Sendable, Equatable {
    public let apiBaseURL: URL
    public let apiSignatureSecret: String

    public init(apiBaseURL: URL, apiSignatureSecret: String = "") {
        self.apiBaseURL = apiBaseURL
        self.apiSignatureSecret = apiSignatureSecret
    }

    /// 从环境变量或 Info.plist 读取 STARVEIL_API_HOST 与 STARVEIL_API_SIGNATURE_SECRET。
    /// - `STARVEIL_API_HOST` 缺省或非 HTTPS 时失败；
    /// - Release 构建下 `STARVEIL_API_SIGNATURE_SECRET` 缺失时 fail-fast，避免发出空密钥包被服务端 403 拒绝。
    public static func resolve(
        bundle: Bundle = .main,
        environment: [String: String] = ProcessInfo.processInfo.environment,
        requireSignatureSecret: Bool? = nil
    ) -> AppResult<StarveilAppConfig> {
        let rawHost = readValue(key: "STARVEIL_API_HOST", bundle: bundle, environment: environment)
        let normalized = rawHost.contains("://") ? rawHost : (rawHost.isEmpty ? "" : "https://\(rawHost)")
        guard let url = URL(string: normalized), url.scheme?.lowercased() == "https", url.host != nil else {
            return .failure(.unknown(message: "STARVEIL_API_HOST 未配置或非合法 HTTPS 地址"))
        }
        let secret = readValue(
            key: "STARVEIL_API_SIGNATURE_SECRET",
            bundle: bundle,
            environment: environment
        )
        let enforceSecret = requireSignatureSecret ?? Self.isReleaseBuild
        if enforceSecret && secret.isEmpty {
            return .failure(.unknown(message: "Release 构建缺少接口签名密钥 STARVEIL_API_SIGNATURE_SECRET"))
        }
        return .success(StarveilAppConfig(apiBaseURL: url, apiSignatureSecret: secret))
    }

    private static var isReleaseBuild: Bool {
        #if DEBUG
        return false
        #else
        return true
        #endif
    }

    private static func readValue(
        key: String,
        bundle: Bundle,
        environment: [String: String]
    ) -> String {
        let envVal = sanitized(environment[key])
        if !envVal.isEmpty { return envVal }
        return sanitized(bundle.object(forInfoDictionaryKey: key) as? String)
    }

    private static func sanitized(_ raw: String?) -> String {
        let trimmed = raw?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        if trimmed.hasPrefix("$(") && trimmed.hasSuffix(")") { return "" }
        return trimmed
    }
}

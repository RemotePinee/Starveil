import CoreCommon
import Foundation

/// 应用启动期配置解析，校验编译期注入的 API 基址。
public struct StarveilAppConfig: Sendable, Equatable {
    public let apiBaseURL: URL

    public init(apiBaseURL: URL) {
        self.apiBaseURL = apiBaseURL
    }

    /// 从环境变量或 Info.plist 读取 STARVEIL_API_HOST，缺省或非 HTTPS 时失败。
    public static func resolve(
        bundle: Bundle = .main,
        environment: [String: String] = ProcessInfo.processInfo.environment
    ) -> AppResult<StarveilAppConfig> {
        let envHost = environment["STARVEIL_API_HOST"]?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        let plistHost = (bundle.object(forInfoDictionaryKey: "STARVEIL_API_HOST") as? String)?
            .trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        let raw = envHost.isEmpty ? plistHost : envHost
        let normalized = raw.contains("://") ? raw : (raw.isEmpty ? "" : "https://\(raw)")
        guard let url = URL(string: normalized), url.scheme?.lowercased() == "https", url.host != nil else {
            return .failure(.unknown(message: "STARVEIL_API_HOST 未配置或非合法 HTTPS 地址"))
        }
        return .success(StarveilAppConfig(apiBaseURL: url))
    }
}

import CoreModel
import Foundation
#if canImport(WebKit)
import WebKit
#endif

/// 受限解析探测器：限制并发 2、超时 15s、非持久化 Cookie 与 ParseHostPolicy 白名单。
public actor RestrictedWebProbe {
    public static let maxConcurrency = 2
    public static let timeoutSeconds = ParseRules.lineProbeSeconds

    private var activeCount = 0

    public init() {}

    public func canAcceptProbe(for urlString: String) -> Bool {
        ParseHostPolicy.permits(urlString) && activeCount < Self.maxConcurrency
    }

    public func withSlot<T: Sendable>(
        urlString: String,
        operation: @Sendable () async -> T?
    ) async -> T? {
        guard ParseHostPolicy.permits(urlString), activeCount < Self.maxConcurrency else {
            return nil
        }
        activeCount += 1
        defer { activeCount -= 1 }
        return await operation()
    }

    #if canImport(WebKit)
    @MainActor
    public static func makeRestrictedConfiguration() -> WKWebViewConfiguration {
        let config = WKWebViewConfiguration()
        config.websiteDataStore = .nonPersistent()
        #if os(iOS)
        config.allowsInlineMediaPlayback = true
        #endif
        return config
    }
    #endif
}

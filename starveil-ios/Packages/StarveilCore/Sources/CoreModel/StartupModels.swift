import Foundation

/// 详情页三区块显隐配置（来自 `v1.main/startup` 的 `detail_sections`）。
public struct DetailSectionsConfig: Sendable, Equatable, Codable {
    public let recommend: Bool
    public let score: Bool
    public let comment: Bool

    public init(recommend: Bool = true, score: Bool = true, comment: Bool = true) {
        self.recommend = recommend
        self.score = score
        self.comment = comment
    }

    public static let allEnabled = DetailSectionsConfig()
}

/// 登录与注册策略配置（来自 `v1.main/startup`）。
public struct AuthPolicyConfig: Sendable, Equatable, Codable {
    public let forceLogin: Bool
    public let loginDefault: String
    public let loginModes: [String]
    public let registerModes: [String]
    public let deviceRecovery: Bool
    public let agreementURL: String
    public let privacyURL: String

    public init(
        forceLogin: Bool = false,
        loginDefault: String = "device",
        loginModes: [String] = ["device", "password"],
        registerModes: [String] = ["account"],
        deviceRecovery: Bool = true,
        agreementURL: String = "",
        privacyURL: String = ""
    ) {
        self.forceLogin = forceLogin
        self.loginDefault = loginDefault
        self.loginModes = loginModes
        self.registerModes = registerModes
        self.deviceRecovery = deviceRecovery
        self.agreementURL = agreementURL
        self.privacyURL = privacyURL
    }

    public static let `default` = AuthPolicyConfig()

    public var supportsDeviceLogin: Bool {
        loginModes.isEmpty || loginModes.contains("device")
    }

    public var supportsPasswordLogin: Bool {
        loginModes.isEmpty || loginModes.contains("password")
    }

    public var supportsRegister: Bool {
        !registerModes.isEmpty
    }

    public var safeAgreementURL: URL? { Self.parseHttpURL(agreementURL) }
    public var safePrivacyURL: URL? { Self.parseHttpURL(privacyURL) }

    private static func parseHttpURL(_ raw: String) -> URL? {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard let parsed = URL(string: trimmed),
              let scheme = parsed.scheme?.lowercased(),
              scheme == "https" || scheme == "http" else { return nil }
        return parsed
    }
}

/// 自建素材直投广告位（来自 `v1.main/startup` 的 `ads.*`）。
public struct DirectAdSlot: Sendable, Equatable, Codable {
    public let status: Int
    public let image: String
    public let url: String
    public let title: String
    public let subtitle: String
    public let interval: Int
    public let seconds: Int

    public init(
        status: Int = 0,
        image: String = "",
        url: String = "",
        title: String = "",
        subtitle: String = "",
        interval: Int = 0,
        seconds: Int = 3
    ) {
        self.status = status
        self.image = image
        self.url = url
        self.title = title
        self.subtitle = subtitle
        self.interval = interval
        self.seconds = seconds
    }

    /// 仅当广告位开启且具备有效图片地址时展示。
    public var isDrawable: Bool {
        status == 1 && !image.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    /// 规范化 HTTPS 跳转链接（拒绝非 http/https 协议）。
    public var safeTargetURL: URL? {
        let trimmed = url.trimmingCharacters(in: .whitespacesAndNewlines)
        guard let parsed = URL(string: trimmed),
              let scheme = parsed.scheme?.lowercased(),
              scheme == "https" || scheme == "http" else { return nil }
        return parsed
    }

    public var displaySeconds: Int {
        seconds > 0 ? seconds : 3
    }
}

/// iOS 自建直投广告合集（不含 TradPlus SDK）。
public struct DirectAdsConfig: Sendable, Equatable, Codable {
    public let splash: DirectAdSlot?
    public let feed: DirectAdSlot?
    public let pause: DirectAdSlot?
    public let banner: DirectAdSlot?

    public init(
        splash: DirectAdSlot? = nil,
        feed: DirectAdSlot? = nil,
        pause: DirectAdSlot? = nil,
        banner: DirectAdSlot? = nil
    ) {
        self.splash = splash
        self.feed = feed
        self.pause = pause
        self.banner = banner
    }

    public static let empty = DirectAdsConfig()
}

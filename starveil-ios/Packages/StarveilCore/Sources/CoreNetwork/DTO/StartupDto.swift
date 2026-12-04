import CoreModel
import Foundation

/// 底部栏配置项 DTO。
public struct BottomTabDto: Decodable, Sendable {
    public let id: String
    public let label: String
    public let icon: String?
    public let visible: Bool?
    public let order: Int?
    public let mode: String?

    public func toDomain() -> BottomTabSpec {
        let resolvedMode = (mode ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        let resolvedIcon = (icon ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        return BottomTabSpec(id: id, title: label, mode: resolvedMode, icon: resolvedIcon)
    }
}

/// 支付方式配置 DTO。
public struct PaymentOptionDto: Decodable, Sendable {
    public let payment: String
    public let name: String
    public let status: Int

    public func toDomain() -> PaymentOption {
        PaymentOption(payment: payment, name: name, status: status)
    }
}

/// 兼容后端 String/Int 混用字段的解码器（如 `"1"` 与 `1`）。
public struct FlexibleInt: Decodable, Sendable, Equatable {
    public let value: Int

    public init(from decoder: Decoder) throws {
        let container = try decoder.singleValueContainer()
        if let intVal = try? container.decode(Int.self) {
            self.value = intVal
        } else if let strVal = try? container.decode(String.self), let parsed = Int(strVal) {
            self.value = parsed
        } else {
            self.value = 0
        }
    }
}

/// 启动配置 DTO（v1.main/startup）。
public struct StartupDto: Decodable, Sendable {
    public let appThemeUi: String?
    public let memberEnabled: FlexibleInt?
    public let bottomTabs: [BottomTabDto]?
    public let payments: [PaymentOptionDto]?
    public let homeModules: [String]?
    public let searchHot: [String]?

    public var isMemberEnabled: Bool {
        (memberEnabled?.value ?? 0) == 1
    }

    private enum CodingKeys: String, CodingKey {
        case appThemeUi = "app_theme_ui"
        case memberEnabled = "member_enabled"
        case bottomTabs = "bottom_tabs"
        case payments
        case homeModules = "home_modules"
        case searchHot = "search_hot"
    }
}

/// 首页推荐列表 DTO（v1.main/featured）。
public struct FeaturedDto: Decodable, Sendable {
    public let title: String?
    public let subtitle: String?
    public let vods: [VodSummaryDto]
}

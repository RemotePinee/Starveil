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

/// 短剧分类条目 DTO（`shortplay_types` / `shortplay_tabs`）。
public struct ShortplayTypeDto: Decodable, Sendable {
    public let typeId: Int
    public let typeName: String

    private enum CodingKeys: String, CodingKey {
        case typeId = "type_id"
        case typeName = "type_name"
    }

    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        typeId = (try? container.decode(FlexibleInt.self, forKey: .typeId).value) ?? 0
        typeName = (try? container.decode(String.self, forKey: .typeName)) ?? ""
    }

    public func toDomain() -> ShortplayCategoryNode? {
        guard typeId > 0 else { return nil }
        return ShortplayCategoryNode(id: typeId, name: typeName)
    }
}

/// 短剧分类树节点 DTO（`shortplay_categories`）。
public struct ShortplayCategoryDto: Decodable, Sendable {
    public let id: Int
    public let name: String
    public let children: [ShortplayCategoryDto]

    private enum CodingKeys: String, CodingKey {
        case id
        case name
        case children
    }

    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        id = (try? container.decode(FlexibleInt.self, forKey: .id).value) ?? 0
        name = (try? container.decode(String.self, forKey: .name)) ?? ""
        children = (try? container.decode([ShortplayCategoryDto].self, forKey: .children)) ?? []
    }

    public func toDomain() -> ShortplayCategoryNode? {
        guard id > 0 else { return nil }
        return ShortplayCategoryNode(
            id: id,
            name: name,
            children: children.compactMap { $0.toDomain() }
        )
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
    public let shortplayTypeId: FlexibleInt?
    public let shortplaySearchTypeId: FlexibleInt?
    public let shortplayTypes: [ShortplayTypeDto]?
    public let shortplayTabs: [ShortplayTypeDto]?
    public let shortplayCategories: [ShortplayCategoryDto]?

    public var isMemberEnabled: Bool {
        (memberEnabled?.value ?? 0) == 1
    }

    public func toShortplayConfig() -> ShortplayConfig {
        let primaryId = max(0, shortplayTypeId?.value ?? 0)
        let searchId = max(0, shortplaySearchTypeId?.value ?? 0)
        var mappedTypes = (shortplayTypes ?? []).compactMap { $0.toDomain() }
        if mappedTypes.isEmpty, primaryId > 0 {
            mappedTypes = [ShortplayCategoryNode(id: primaryId, name: "")]
        }
        let mappedTabs = (shortplayTabs ?? []).compactMap { $0.toDomain() }
        var mappedTree = (shortplayCategories ?? []).compactMap { $0.toDomain() }
        if mappedTree.isEmpty, !mappedTypes.isEmpty {
            mappedTree = [ShortplayCategoryNode(id: 0, name: "", children: mappedTypes)]
        }
        return ShortplayConfig(
            typeId: primaryId,
            searchTypeId: searchId,
            types: mappedTypes,
            tabs: mappedTabs,
            categories: mappedTree
        )
    }

    private enum CodingKeys: String, CodingKey {
        case appThemeUi = "app_theme_ui"
        case memberEnabled = "member_enabled"
        case bottomTabs = "bottom_tabs"
        case payments
        case homeModules = "home_modules"
        case searchHot = "search_hot"
        case shortplayTypeId = "shortplay_type_id"
        case shortplaySearchTypeId = "shortplay_search_type_id"
        case shortplayTypes = "shortplay_types"
        case shortplayTabs = "shortplay_tabs"
        case shortplayCategories = "shortplay_categories"
    }
}

/// 首页推荐列表 DTO（v1.main/featured）。
public struct FeaturedDto: Decodable, Sendable {
    public let title: String?
    public let subtitle: String?
    public let vods: [VodSummaryDto]
}

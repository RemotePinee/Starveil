import Foundation

/// 底部导航栏配置模型，最多允许 5 个 Tab（由 mode 决定跳转页，icon 决定图标）。
public struct BottomTabSpec: Sendable, Equatable, Codable {
    public static let maxBottomTabs = 5

    public let id: String
    public let title: String
    public let mode: String
    public let icon: String

    public var isShortplay: Bool { mode == "shortplay" }

    public init(id: String, title: String, mode: String = "", icon: String = "") {
        self.id = id
        self.title = title
        self.mode = mode.isEmpty ? Self.defaultMode(for: id) : mode
        self.icon = icon.isEmpty ? id : icon
    }

    public static func defaultMode(for id: String) -> String {
        switch id {
        case "home":
            return "home"
        case "rank":
            return "rank"
        case "member":
            return "vip"
        case "mine", "user":
            return "user"
        case "shortplay":
            return "shortplay"
        case "live":
            return "live"
        default:
            return "topic"
        }
    }

    public static func clamped(_ tabs: [BottomTabSpec]) -> [BottomTabSpec] {
        Array(tabs.prefix(maxBottomTabs))
    }
}

import SwiftUI
#if canImport(UIKit)
import UIKit
#endif

#if canImport(UIKit)
public extension Color {
    /// 令牌层专用 SwiftUI Color → UIKit UIColor 桥接（供 AVRoutePickerView 等系统控件着色）。
    var uiKitColor: UIColor { UIColor(self) }
}
#endif

/// 圆角语义令牌（4 / 8 / 12 / 16 / 24 / capsule）。
public enum AppShape {
    public static let xs: CGFloat = 4
    public static let sm: CGFloat = 8
    public static let md: CGFloat = 12
    public static let lg: CGFloat = 16
    public static let xl: CGFloat = 24
    public static let capsule: CGFloat = 999
}

/// 图标尺寸令牌（17 / 21 / 23 / 25 / 33 / 37 pt）。
public enum IconSize {
    public static let xs: CGFloat = 17
    public static let sm: CGFloat = 21
    public static let md: CGFloat = 23
    public static let lg: CGFloat = 25
    public static let xl: CGFloat = 33
    public static let xxl: CGFloat = 37
    /// 仅供内部令牌与组件读取的透明度常量，避免业务层手写裸小数。
    public static let glassOpacity: Double = 0.24
}

/// 动效时长令牌（120 / 200 / 320 ms）。
public enum Motion {
    public static let fast: Double = 0.12
    public static let medium: Double = 0.20
    public static let slow: Double = 0.32
}

/// 后端动态色值解析器（仅允许在 Token 层解析 ARGB/RGB 十六进制）。
public enum ColorTokenParser {
    public static func parseArgbHexOrNull(_ raw: String?) -> Color? {
        let trimmed = raw?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        guard trimmed.hasPrefix("#") else {
            return nil
        }
        let hex = String(trimmed.dropFirst())
        guard hex.count == 6 || hex.count == 8, let parsed = UInt32(hex, radix: 16) else {
            return nil
        }
        let argb = hex.count == 6 ? (0xFF00_0000 | parsed) : parsed
        return Color(argb: argb)
    }
}

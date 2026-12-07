import SwiftUI

/// 原色层（影院暗底中性色与语义色板）：全工程唯一允许出现颜色字面量的地方。
enum Palette {
    // MARK: Cinema Neutrals
    /// 全站统一胶片黑画布 #08070A
    static let canvas = Color(argb: 0xFF08070A)
    /// 弹层/Sheet 背景 #17151B
    static let sheet = Color(argb: 0xFF17151B)
    /// 海报占位与空面 #1A181D
    static let placeholder = Color(argb: 0xFF1A181D)
    static let oledBlack = Color(argb: 0xFF000000)

    // MARK: Cinema Monochrome Accent (极简影院风)
    static let cinemaSilver = Color(argb: 0xFFDCE0EA)
    /// 深空月光靛蓝微光（极低饱和，融进 #08070A 不抢海报风头）
    static let auroraMoonlight: [Color] = [
        Color(argb: 0xFF1B2436), Color(argb: 0xFF121724), Color(argb: 0xFF182030)
    ]

    // MARK: Accents & Status
    static let coral500 = Color(argb: 0xFFFF4159)
    static let success = Color(argb: 0xFF5FBF8A)
    static let warning = Color(argb: 0xFFD9A050)

    // MARK: Pro Gold
    static let goldTop = Color(argb: 0xFFF2C46B)
    static let goldBottom = Color(argb: 0xFFD98E3A)

    // MARK: Surfaces & Glass
    static let glassFill = Color(argb: 0x0AFFFFFF)
    static let glassChip = Color(argb: 0x16FFFFFF)
    static let glassBorder = Color(argb: 0x24FFFFFF)
    static let glassHairline = Color(argb: 0x0FFFFFFF)
    static let white = Color(argb: 0xFFFFFFFF)
    static let white90 = Color(argb: 0xE6FFFFFF)
    static let white75 = Color(argb: 0xBFFFFFFF)
    static let white50 = Color(argb: 0x80FFFFFF)
    static let white24 = Color(argb: 0x3DFFFFFF)
    static let textOnLight = Color(argb: 0xFF111216)

    static let moss900 = Color(argb: 0xFF24312A)
    static let moss950 = Color(argb: 0xFF101613)

    static let scrimTop = Color(argb: 0x00000000)
    static let scrimMid = Color(argb: 0x66000000)
    static let scrimBottom = Color(argb: 0x99000000)
    static let posterShadow = Color(argb: 0x4D000000)

    static let danmuSwatches: [Color] = [
        white,
        coral500,
        Color(argb: 0xFFFF8A00),
        Color(argb: 0xFFFFD700),
        Color(argb: 0xFF39D98A),
        Color(argb: 0xFF25CEE8),
        Color(argb: 0xFF4A9BFF),
        Color(argb: 0xFF9B6BFF),
        Color(argb: 0xFFFF6FA8),
        Color(argb: 0xFFC9CBD3)
    ]
}

extension Color {
    init(argb: UInt32) {
        let alpha = Double((argb >> 24) & 0xFF) / 255.0
        let red = Double((argb >> 16) & 0xFF) / 255.0
        let green = Double((argb >> 8) & 0xFF) / 255.0
        let blue = Double(argb & 0xFF) / 255.0
        self.init(.sRGB, red: red, green: green, blue: blue, opacity: alpha)
    }
}

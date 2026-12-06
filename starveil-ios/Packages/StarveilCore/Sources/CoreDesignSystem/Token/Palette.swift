import SwiftUI

/// 原色层（Starveil 6 套品牌色 + 影院暗底中性色）：全工程唯一允许出现颜色字面量的地方。
enum Palette {
    // MARK: Cinema Neutrals
    /// 全站统一胶片黑画布 #08070A
    static let canvas = Color(argb: 0xFF08070A)
    /// 弹层/Sheet 背景 #17151B
    static let sheet = Color(argb: 0xFF17151B)
    /// 海报占位与空面 #1A181D
    static let placeholder = Color(argb: 0xFF1A181D)
    static let oledBlack = Color(argb: 0xFF000000)

    // MARK: Cinema Monochrome Accent (方案 1：Apple TV+ / Infuse 极简影院风)
    static let cinemaSilver = Color(argb: 0xFFDCE0EA)
    /// 深空月光靛蓝微光（极低饱和，融进 #08070A 不抢海报风头）
    static let auroraMoonlight: [Color] = [
        Color(argb: 0xFF1B2436), Color(argb: 0xFF121724), Color(argb: 0xFF182030)
    ]

    // MARK: Starveil 6 Skins (保留给单测与历史兼容)
    /// 默认：星幕青 #25CEE8
    static let aqua500 = Color(argb: 0xFF25CEE8)
    static let aqua700 = Color(argb: 0xFF0E8AA3)
    /// "1" 石墨灰 #B4B4B4
    static let ink300 = Color(argb: 0xFFB4B4B4)
    static let ink500 = Color(argb: 0xFF6E727D)
    /// "2" 暖金琥珀 #FFB020
    static let amber500 = Color(argb: 0xFFFFB020)
    static let amber700 = Color(argb: 0xFFB87312)
    /// "3" 樱花粉 #FF679A
    static let pink500 = Color(argb: 0xFFFF679A)
    static let pink700 = Color(argb: 0xFFB83463)
    /// "4" 霓虹紫 #7C5CFF
    static let violet500 = Color(argb: 0xFF7C5CFF)
    static let violet700 = Color(argb: 0xFF492ECC)
    /// "5" 天空蓝 #03A9F4
    static let azure500 = Color(argb: 0xFF03A9F4)
    static let azure700 = Color(argb: 0xFF026DA6)

    // MARK: Accents & Status
    static let coral500 = Color(argb: 0xFFFF4159)
    static let success = Color(argb: 0xFF5FBF8A)
    static let warning = Color(argb: 0xFFD9A050)
    static let info = Color(argb: 0xFF6BA8F2)
    static let danger = Color(argb: 0xFFE5484D)

    // MARK: Pro Gold
    static let goldTop = Color(argb: 0xFFF2C46B)
    static let goldBottom = Color(argb: 0xFFD98E3A)

    // MARK: Aurora Glow Patches (6 套皮肤各自低饱和影院极光)
    static let auroraAqua: [Color] = [
        Color(argb: 0xFF0B424F), Color(argb: 0xFF072834), Color(argb: 0xFF0D3542)
    ]
    static let auroraGraphite: [Color] = [
        Color(argb: 0xFF262A34), Color(argb: 0xFF1A1D26), Color(argb: 0xFF2A2D36)
    ]
    static let auroraAmber: [Color] = [
        Color(argb: 0xFF472E0A), Color(argb: 0xFF2E1C06), Color(argb: 0xFF3D2609)
    ]
    static let auroraPink: [Color] = [
        Color(argb: 0xFF4A152B), Color(argb: 0xFF300D1C), Color(argb: 0xFF3E1225)
    ]
    static let auroraViolet: [Color] = [
        Color(argb: 0xFF271A57), Color(argb: 0xFF18103B), Color(argb: 0xFF22164A)
    ]
    static let auroraAzure: [Color] = [
        Color(argb: 0xFF093454), Color(argb: 0xFF062138), Color(argb: 0xFF082B47)
    ]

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
    static let mutedOnLight = Color(argb: 0xFF5A5C66)
    static let faintOnLight = Color(argb: 0xFF9A9CA6)
    static let paper50 = Color(argb: 0xFFFFFFFF)
    static let paper100 = Color(argb: 0xFFF7F8FA)
    static let paper200 = Color(argb: 0xFFEFF1F5)
    static let paper300 = Color(argb: 0xFFE4E7EE)

    static let moss900 = Color(argb: 0xFF24312A)
    static let moss800 = Color(argb: 0xFF2F4738)
    static let moss850 = Color(argb: 0xFF16221B)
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
        aqua500,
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

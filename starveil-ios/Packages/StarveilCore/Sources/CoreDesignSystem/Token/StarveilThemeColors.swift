import SwiftUI

/// RGB 通道分量（0.0 ~ 1.0），用于 WCAG 对比度计算。
public struct RGBComponents: Sendable {
    public let red: Double
    public let green: Double
    public let blue: Double

    public init(red: Double, green: Double, blue: Double) {
        self.red = red
        self.green = green
        self.blue = blue
    }
}

/// Starveil 6 套 `app_theme_ui` 语义色主题（#08070A 影院暗底 + 动态品牌强调色与极光色板）。
public struct StarveilTheme: Sendable {
    public let primary: Color
    public let primaryDeep: Color
    public let onPrimary: Color
    public let secondary: Color
    public let onSecondary: Color
    public let background: Color
    public let surfaceElevated: Color
    public let surfaceCard: Color
    public let textPrimary: Color
    public let textMuted: Color
    public let textFaint: Color
    public let divider: Color
    public let chipBackground: Color
    public let badge: Color
    public let brandGold: Color
    public let brandGoldDeep: Color
    public let success: Color
    public let warning: Color
    public let memberMossStart: Color
    public let memberMossEnd: Color
    public let memberText: Color
    public let onImage: Color
    public let imageGlass: Color
    public let onImageSubtle: Color
    public let onImageFaint: Color
    public let onImageSurface: Color
    public let ctaBackground: Color
    public let ctaForeground: Color
    public let glassFill: Color
    public let glassBorder: Color
    public let posterShadow: Color
    public let playerControlBackground: Color
    public let heroScrimStart: Color
    public let heroScrimEnd: Color
    public let danmuColors: [Color]
    public let danmuText: Color
    public let auroraColors: [Color]
    public let brandAmbientPalette: AmbientPalette

    public var brandGradient: LinearGradient {
        LinearGradient(colors: [primary, primaryDeep], startPoint: .topLeading, endPoint: .bottomTrailing)
    }

    public var goldGradient: LinearGradient {
        LinearGradient(colors: [brandGold, brandGoldDeep], startPoint: .topLeading, endPoint: .bottomTrailing)
    }

    /// iOS 独立极简影院风主题（方案 1：纯白主控 + 深空月光靛蓝微光 + 尊享暖金，不跟随后台主题色）。
    public static let cinema = buildTheme(spec: SkinPaletteSpec.cinema, darkTheme: true)

    public static func resolve(skinCode: String, darkTheme: Bool = true) -> StarveilTheme {
        let spec = SkinPaletteSpec.spec(for: skinCode)
        return buildTheme(spec: spec, darkTheme: darkTheme)
    }

    /// 按 WCAG 相对亮度计算前景文字色（亮底配深字，暗底配白字）。
    public static func onColorFor(_ rgb: RGBComponents) -> Color {
        let luminance = 0.2126 * linearize(rgb.red)
            + 0.7152 * linearize(rgb.green)
            + 0.0722 * linearize(rgb.blue)
        return luminance > 0.35 ? Palette.textOnLight : Palette.white
    }

    private static func linearize(_ channel: Double) -> Double {
        channel <= 0.03928 ? channel / 12.92 : pow((channel + 0.055) / 1.055, 2.4)
    }

    private static func buildTheme(spec: SkinSpec, darkTheme: Bool) -> StarveilTheme {
        StarveilTheme(
            primary: spec.accent,
            primaryDeep: spec.deep,
            onPrimary: onColorFor(spec.accentRGB),
            secondary: spec.badge,
            onSecondary: onColorFor(spec.badgeRGB),
            background: darkTheme ? Palette.canvas : Palette.paper100,
            surfaceElevated: darkTheme ? Palette.sheet : Palette.paper50,
            surfaceCard: darkTheme ? Palette.placeholder : Palette.paper200,
            textPrimary: darkTheme ? Palette.white : Palette.textOnLight,
            textMuted: darkTheme ? Palette.white75 : Palette.mutedOnLight,
            textFaint: darkTheme ? Palette.white50 : Palette.faintOnLight,
            divider: darkTheme ? Palette.glassHairline : Palette.paper300,
            chipBackground: darkTheme ? Palette.glassChip : Palette.paper200,
            badge: spec.badge,
            brandGold: Palette.goldTop,
            brandGoldDeep: Palette.goldBottom,
            success: Palette.success,
            warning: Palette.warning,
            memberMossStart: darkTheme ? Palette.moss900 : Palette.moss800,
            memberMossEnd: darkTheme ? Palette.moss950 : Palette.moss850,
            memberText: Palette.goldTop,
            onImage: Palette.white,
            imageGlass: Palette.white24,
            onImageSubtle: Palette.white90,
            onImageFaint: Palette.white75,
            onImageSurface: Palette.oledBlack,
            ctaBackground: darkTheme ? Palette.white : Palette.textOnLight,
            ctaForeground: darkTheme ? Palette.oledBlack : Palette.white,
            glassFill: darkTheme ? Palette.glassFill : Palette.paper50,
            glassBorder: darkTheme ? Palette.glassBorder : Palette.paper300,
            posterShadow: Palette.posterShadow,
            playerControlBackground: Palette.scrimMid,
            heroScrimStart: Palette.scrimTop,
            heroScrimEnd: Palette.scrimBottom,
            danmuColors: Palette.danmuSwatches,
            danmuText: Palette.white,
            auroraColors: spec.aurora,
            brandAmbientPalette: spec.ambient
        )
    }
}

private struct SkinSpec {
    let accent: Color
    let deep: Color
    let accentRGB: RGBComponents
    let badge: Color
    let badgeRGB: RGBComponents
    let aurora: [Color]
    let ambient: AmbientPalette
}

private enum SkinPaletteSpec {
    private static let coralRGB = RGBComponents(red: 1.0, green: 0.255, blue: 0.349)
    private static let goldRGB = RGBComponents(red: 0.949, green: 0.769, blue: 0.420)
    private static let pinkRGB = RGBComponents(red: 1.0, green: 0.404, blue: 0.604)
    private static let amberRGB = RGBComponents(red: 1.0, green: 0.690, blue: 0.125)

    static func spec(for code: String) -> SkinSpec {
        switch code.trimmingCharacters(in: .whitespacesAndNewlines) {
        case "1": return graphite
        case "2": return amber
        case "3": return pink
        case "4": return violet
        case "5": return azure
        default: return aqua
        }
    }

    /// 方案 1：极简影院风（纯白/微银主控 + 暗黑高对比字 + 月光靛蓝极光）
    static let cinema = SkinSpec(
        accent: Palette.white,
        deep: Palette.cinemaSilver,
        accentRGB: RGBComponents(red: 1.0, green: 1.0, blue: 1.0),
        badge: Palette.coral500,
        badgeRGB: coralRGB,
        aurora: Palette.auroraMoonlight,
        ambient: AmbientPalette(colors: [
            SIMD3(0.11, 0.14, 0.21), SIMD3(0.08, 0.10, 0.16),
            SIMD3(0.09, 0.12, 0.18), SIMD3(0.12, 0.15, 0.23)
        ])
    )

    /// 默认：星幕青 #25CEE8
    private static let aqua = SkinSpec(
        accent: Palette.aqua500,
        deep: Palette.aqua700,
        accentRGB: RGBComponents(red: 0.145, green: 0.808, blue: 0.910),
        badge: Palette.coral500,
        badgeRGB: coralRGB,
        aurora: Palette.auroraAqua,
        ambient: AmbientPalette(colors: [
            SIMD3(0.05, 0.28, 0.34), SIMD3(0.03, 0.17, 0.22),
            SIMD3(0.04, 0.21, 0.26), SIMD3(0.06, 0.32, 0.38)
        ])
    )

    /// "1" 石墨灰 #B4B4B4
    private static let graphite = SkinSpec(
        accent: Palette.ink300,
        deep: Palette.ink500,
        accentRGB: RGBComponents(red: 0.706, green: 0.706, blue: 0.706),
        badge: Palette.goldTop,
        badgeRGB: goldRGB,
        aurora: Palette.auroraGraphite,
        ambient: AmbientPalette(colors: [
            SIMD3(0.18, 0.20, 0.24), SIMD3(0.12, 0.14, 0.18),
            SIMD3(0.14, 0.16, 0.20), SIMD3(0.20, 0.22, 0.26)
        ])
    )

    /// "2" 暖金琥珀 #FFB020
    private static let amber = SkinSpec(
        accent: Palette.amber500,
        deep: Palette.amber700,
        accentRGB: amberRGB,
        badge: Palette.coral500,
        badgeRGB: coralRGB,
        aurora: Palette.auroraAmber,
        ambient: AmbientPalette(colors: [
            SIMD3(0.32, 0.20, 0.05), SIMD3(0.20, 0.12, 0.03),
            SIMD3(0.24, 0.15, 0.04), SIMD3(0.36, 0.23, 0.06)
        ])
    )

    /// "3" 樱花粉 #FF679A
    private static let pink = SkinSpec(
        accent: Palette.pink500,
        deep: Palette.pink700,
        accentRGB: pinkRGB,
        badge: Palette.coral500,
        badgeRGB: coralRGB,
        aurora: Palette.auroraPink,
        ambient: AmbientPalette(colors: [
            SIMD3(0.34, 0.09, 0.19), SIMD3(0.22, 0.06, 0.12),
            SIMD3(0.26, 0.07, 0.15), SIMD3(0.38, 0.11, 0.22)
        ])
    )

    /// "4" 霓虹紫 #7C5CFF
    private static let violet = SkinSpec(
        accent: Palette.violet500,
        deep: Palette.violet700,
        accentRGB: RGBComponents(red: 0.486, green: 0.361, blue: 1.0),
        badge: Palette.pink500,
        badgeRGB: pinkRGB,
        aurora: Palette.auroraViolet,
        ambient: AmbientPalette(colors: [
            SIMD3(0.18, 0.12, 0.38), SIMD3(0.11, 0.07, 0.26),
            SIMD3(0.14, 0.09, 0.30), SIMD3(0.22, 0.14, 0.42)
        ])
    )

    /// "5" 天空蓝 #03A9F4
    private static let azure = SkinSpec(
        accent: Palette.azure500,
        deep: Palette.azure700,
        accentRGB: RGBComponents(red: 0.012, green: 0.663, blue: 0.957),
        badge: Palette.amber500,
        badgeRGB: amberRGB,
        aurora: Palette.auroraAzure,
        ambient: AmbientPalette(colors: [
            SIMD3(0.04, 0.22, 0.36), SIMD3(0.02, 0.14, 0.24),
            SIMD3(0.03, 0.17, 0.29), SIMD3(0.05, 0.26, 0.40)
        ])
    )
}

private struct StarveilThemeKey: EnvironmentKey {
    static let defaultValue = StarveilTheme.cinema
}

public extension EnvironmentValues {
    var starveilTheme: StarveilTheme {
        get { self[StarveilThemeKey.self] }
        set { self[StarveilThemeKey.self] = newValue }
    }
}

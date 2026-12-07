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

    /// iOS 独立极简影院风主题（纯白主控 + 深空月光靛蓝微光 + 尊享暖金）。
    public static let cinema = StarveilTheme(
        primary: Palette.white,
        primaryDeep: Palette.cinemaSilver,
        onPrimary: onColorFor(RGBComponents(red: 1.0, green: 1.0, blue: 1.0)),
        secondary: Palette.coral500,
        onSecondary: onColorFor(RGBComponents(red: 1.0, green: 0.255, blue: 0.349)),
        background: Palette.canvas,
        surfaceElevated: Palette.sheet,
        surfaceCard: Palette.placeholder,
        textPrimary: Palette.white,
        textMuted: Palette.white75,
        textFaint: Palette.white50,
        divider: Palette.glassHairline,
        chipBackground: Palette.glassChip,
        badge: Palette.coral500,
        brandGold: Palette.goldTop,
        brandGoldDeep: Palette.goldBottom,
        success: Palette.success,
        warning: Palette.warning,
        memberMossStart: Palette.moss900,
        memberMossEnd: Palette.moss950,
        memberText: Palette.goldTop,
        onImage: Palette.white,
        imageGlass: Palette.white24,
        onImageSubtle: Palette.white90,
        onImageFaint: Palette.white75,
        onImageSurface: Palette.oledBlack,
        ctaBackground: Palette.white,
        ctaForeground: Palette.oledBlack,
        glassFill: Palette.glassFill,
        glassBorder: Palette.glassBorder,
        posterShadow: Palette.posterShadow,
        playerControlBackground: Palette.scrimMid,
        heroScrimStart: Palette.scrimTop,
        heroScrimEnd: Palette.scrimBottom,
        danmuColors: Palette.danmuSwatches,
        danmuText: Palette.white,
        auroraColors: Palette.auroraMoonlight,
        brandAmbientPalette: AmbientPalette(colors: [
            SIMD3(0.11, 0.14, 0.21), SIMD3(0.08, 0.10, 0.16),
            SIMD3(0.09, 0.12, 0.18), SIMD3(0.12, 0.15, 0.23)
        ])
    )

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

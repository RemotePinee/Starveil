@testable import CoreDesignSystem
import XCTest

final class DesignSystemTests: XCTestCase {
    func testAllSixSkinCodesResolveDistinctThemes() {
        var ambientPalettes: [AmbientPalette] = []
        for code in ["", "1", "2", "3", "4", "5"] {
            let dark = StarveilTheme.resolve(skinCode: code, darkTheme: true)
            let light = StarveilTheme.resolve(skinCode: code, darkTheme: false)
            XCTAssertEqual(dark.danmuColors.count, 10)
            XCTAssertEqual(light.danmuColors.count, 10)
            XCTAssertEqual(dark.auroraColors.count, 3)
            XCTAssertFalse(ambientPalettes.contains(dark.brandAmbientPalette))
            ambientPalettes.append(dark.brandAmbientPalette)
        }
        let fallback = StarveilTheme.resolve(skinCode: "unknown", darkTheme: true)
        let defaultTheme = StarveilTheme.resolve(skinCode: "", darkTheme: true)
        XCTAssertEqual(fallback.brandAmbientPalette, defaultTheme.brandAmbientPalette)
    }

    func testColorTokenParserHandlesValidAndInvalidHex() {
        XCTAssertNotNil(ColorTokenParser.parseArgbHexOrNull("#25CEE8"))
        XCTAssertNotNil(ColorTokenParser.parseArgbHexOrNull("#E6070809"))
        XCTAssertNil(ColorTokenParser.parseArgbHexOrNull("25CEE8"))
        XCTAssertNil(ColorTokenParser.parseArgbHexOrNull("#12345"))
        XCTAssertNil(ColorTokenParser.parseArgbHexOrNull(nil))
    }

    func testWcagOnColorForContrast() {
        XCTAssertNotNil(StarveilTheme.onColorFor(RGBComponents(red: 1, green: 1, blue: 1)))
        XCTAssertNotNil(StarveilTheme.onColorFor(RGBComponents(red: 0.05, green: 0.05, blue: 0.05)))
    }

    func testAllBundledLottieAnimationsDecode() throws {
        for name in ["home_logo_ai", "home_logo_ai_black", "splash_loading", "splash_loading_light"] {
            let url = Bundle.module.url(forResource: name, withExtension: "json", subdirectory: "Animations")
                ?? Bundle.module.url(forResource: name, withExtension: "json")
            let fileURL = try XCTUnwrap(url, "Missing animation \(name)")
            let data = try Data(contentsOf: fileURL)
            let comp = try JSONDecoder().decode(LottieComposition.self, from: data)
            XCTAssertFalse(comp.layers.isEmpty, "Empty layers for \(name)")
        }
    }
}

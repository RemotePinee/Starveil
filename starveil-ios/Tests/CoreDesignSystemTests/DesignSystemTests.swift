@testable import CoreDesignSystem
import XCTest

final class DesignSystemTests: XCTestCase {
    func testCinemaThemeProvidesConsistentTokens() {
        let cinema = StarveilTheme.cinema
        XCTAssertEqual(cinema.danmuColors.count, 10)
        XCTAssertEqual(cinema.auroraColors.count, 3)
        XCTAssertEqual(cinema.brandAmbientPalette.colors.count, 4)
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
        for name in ["home_logo_ai", "splash_loading"] {
            let url = Bundle.module.url(forResource: name, withExtension: "json", subdirectory: "Animations")
                ?? Bundle.module.url(forResource: name, withExtension: "json")
            let fileURL = try XCTUnwrap(url, "Missing animation \(name)")
            let data = try Data(contentsOf: fileURL)
            let comp = try JSONDecoder().decode(LottieComposition.self, from: data)
            XCTAssertFalse(comp.layers.isEmpty, "Empty layers for \(name)")
        }
    }
}

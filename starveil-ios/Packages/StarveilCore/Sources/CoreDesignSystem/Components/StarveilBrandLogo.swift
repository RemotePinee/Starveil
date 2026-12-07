import SwiftUI
#if canImport(UIKit)
import UIKit
#elseif canImport(AppKit)
import AppKit
#endif

/// 从 CoreDesignSystem 资源包加载品牌图标（源自安卓 drawable-nodpi）。
public struct StarveilBrandLogo: View {
    public enum Asset: String, Sendable {
        case homeLogo = "feature_home_logo"
        case splashLockup = "ic_splash_lockup"
    }

    private let asset: Asset

    public init(_ asset: Asset = .homeLogo) {
        self.asset = asset
    }

    public var body: some View {
        if let image = BrandLogoCache.image(for: asset) {
            image
                .resizable()
                .scaledToFit()
        }
    }
}

private enum BrandLogoCache {
    private static let homeLogoImage = loadBundleImage(name: StarveilBrandLogo.Asset.homeLogo.rawValue)
    private static let splashLockupImage = loadBundleImage(name: StarveilBrandLogo.Asset.splashLockup.rawValue)

    static func image(for asset: StarveilBrandLogo.Asset) -> Image? {
        switch asset {
        case .homeLogo:
            return homeLogoImage
        case .splashLockup:
            return splashLockupImage
        }
    }

    private static func loadBundleImage(name: String) -> Image? {
        guard let url = Bundle.module.url(forResource: name, withExtension: "png", subdirectory: "Brand")
                ?? Bundle.module.url(forResource: name, withExtension: "png"),
              let data = try? Data(contentsOf: url) else {
            return nil
        }
        #if canImport(UIKit)
        guard let raw = UIImage(data: data) else { return nil }
        return Image(uiImage: raw.preparingForDisplay() ?? raw)
        #else
        return NSImage(data: data).map { Image(nsImage: $0) }
        #endif
    }
}

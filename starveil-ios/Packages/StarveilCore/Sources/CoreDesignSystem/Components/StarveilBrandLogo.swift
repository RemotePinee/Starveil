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
        if let image = loadBundleImage(name: asset.rawValue, ext: "png") {
            image
                .resizable()
                .scaledToFit()
        }
    }

    private func loadBundleImage(name: String, ext: String) -> Image? {
        guard let url = Bundle.module.url(forResource: name, withExtension: ext, subdirectory: "Brand")
                ?? Bundle.module.url(forResource: name, withExtension: ext),
              let data = try? Data(contentsOf: url) else {
            return nil
        }
        #if canImport(UIKit)
        return UIImage(data: data).map { Image(uiImage: $0) }
        #else
        return NSImage(data: data).map { Image(nsImage: $0) }
        #endif
    }
}

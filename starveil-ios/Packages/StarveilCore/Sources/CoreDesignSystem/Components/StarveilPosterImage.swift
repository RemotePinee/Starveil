import SwiftUI
#if canImport(CoreImage)
import CoreImage
#endif
#if canImport(UIKit)
import UIKit
#elseif canImport(AppKit)
import AppKit
#endif

/// 带内存+磁盘缓存的海报图组件：通过 Color.clear.overlay + clipped 严格锁死宽高比裁切，防止宽图撑破宫格。
public struct StarveilPosterImage: View {
    @Environment(\.starveilTheme) private var theme
    @State private var loadedImage: PlatformImage?
    private let urlString: String
    private let cornerRadius: CGFloat

    public init(urlString: String, cornerRadius: CGFloat = AppShape.sm) {
        self.urlString = urlString
        self.cornerRadius = cornerRadius
    }

    public var body: some View {
        Color.clear
            .background(theme.surfaceCard)
            .overlay {
                if let loadedImage {
                    platformImageView(loadedImage)
                        .resizable()
                        .scaledToFill()
                }
            }
            .clipped()
            .clipShape(RoundedRectangle(cornerRadius: cornerRadius, style: .continuous))
            .task(id: urlString) {
                loadedImage = await PosterImageLoader.shared.load(urlString: urlString)
            }
    }

    private func platformImageView(_ image: PlatformImage) -> Image {
        #if canImport(UIKit)
        Image(uiImage: image)
        #else
        Image(nsImage: image)
        #endif
    }
}

/// 预模糊封面背景（1:1 对齐安卓 `BlurredCoverBackdrop`）：
/// 在后台将封面降采样后一次性高斯模糊并缓存 `UIImage`，绘制阶段零实时 GPU 模糊开销，彻底消除 `RBLayer: full image queue`。
public struct StarveilBlurredBackdrop: View {
    @Environment(\.starveilTheme) private var theme
    @State private var blurredImage: PlatformImage?
    private let urlString: String

    public init(urlString: String) {
        self.urlString = urlString
    }

    public var body: some View {
        Color.clear
            .background(theme.onImageSurface)
            .overlay {
                if let blurredImage {
                    platformImageView(blurredImage)
                        .resizable()
                        .scaledToFill()
                }
            }
            .clipped()
            .task(id: urlString) {
                blurredImage = await PosterImageLoader.shared.loadBlurred(urlString: urlString)
            }
    }

    private func platformImageView(_ image: PlatformImage) -> Image {
        #if canImport(UIKit)
        Image(uiImage: image)
        #else
        Image(nsImage: image)
        #endif
    }
}

#if canImport(UIKit)
private typealias PlatformImage = UIImage
#else
private typealias PlatformImage = NSImage
#endif

/// 从已缓存的海报图提取四象限氛围色板（零重复网络请求）。
public enum StarveilArtworkAmbient {
    public static func palette(for urlString: String) async -> AmbientPalette? {
        #if canImport(UIKit)
        guard let image = await PosterImageLoader.shared.load(urlString: urlString) else {
            return nil
        }
        return await Task.detached(priority: .utility) {
            image.extractAmbientPalette()
        }.value
        #else
        return nil
        #endif
    }
}

private actor PosterImageLoader {
    static let shared = PosterImageLoader()

    private let cache = NSCache<NSString, PlatformImage>()
    private let blurredCache = NSCache<NSString, PlatformImage>()
    private let session: URLSession

    init() {
        let config = URLSessionConfiguration.default
        config.urlCache = URLCache(memoryCapacity: 32 * 1024 * 1024, diskCapacity: 128 * 1024 * 1024)
        config.requestCachePolicy = .returnCacheDataElseLoad
        self.session = URLSession(configuration: config)
    }

    func load(urlString: String) async -> PlatformImage? {
        let trimmed = urlString.trimmingCharacters(in: .whitespacesAndNewlines)
        if let cached = cache.object(forKey: trimmed as NSString) {
            return cached
        }
        guard let url = URL(string: trimmed), url.scheme?.lowercased() == "https" else {
            return nil
        }
        guard let (data, _) = try? await session.data(from: url),
              let image = PlatformImage(data: data) else {
            return nil
        }
        cache.setObject(image, forKey: trimmed as NSString)
        return image
    }

    func loadBlurred(urlString: String) async -> PlatformImage? {
        let trimmed = urlString.trimmingCharacters(in: .whitespacesAndNewlines)
        if let cached = blurredCache.object(forKey: trimmed as NSString) {
            return cached
        }
        guard let raw = await load(urlString: trimmed) else { return nil }
        #if canImport(UIKit) && canImport(CoreImage)
        let blurred = await Task.detached(priority: .userInitiated) {
            Self.makeBlurredThumbnail(from: raw)
        }.value
        if let blurred {
            blurredCache.setObject(blurred, forKey: trimmed as NSString)
        }
        return blurred ?? raw
        #else
        blurredCache.setObject(raw, forKey: trimmed as NSString)
        return raw
        #endif
    }

    private static func makeBlurredThumbnail(from image: PlatformImage) -> PlatformImage? {
        #if canImport(UIKit) && canImport(CoreImage)
        let targetWidth: CGFloat = 128
        let aspect = max(0.25, image.size.height / max(1, image.size.width))
        let thumbSize = CGSize(width: targetWidth, height: min(320, targetWidth * aspect))
        let renderer = UIGraphicsImageRenderer(size: thumbSize)
        let small = renderer.image { _ in
            image.draw(in: CGRect(origin: .zero, size: thumbSize))
        }
        guard let ciInput = CIImage(image: small),
              let filter = CIFilter(name: "CIGaussianBlur") else { return small }
        let clamped = ciInput.clampedToExtent()
        filter.setValue(clamped, forKey: kCIInputImageKey)
        filter.setValue(10.0, forKey: kCIInputRadiusKey)
        guard let output = filter.outputImage?.cropped(to: ciInput.extent),
              let cgImage = blurredCIContext.createCGImage(output, from: ciInput.extent) else {
            return small
        }
        return UIImage(cgImage: cgImage)
        #else
        return image
        #endif
    }
}

#if canImport(UIKit) && canImport(CoreImage)
private let blurredCIContext = CIContext(options: [.useSoftwareRenderer: false])
#endif

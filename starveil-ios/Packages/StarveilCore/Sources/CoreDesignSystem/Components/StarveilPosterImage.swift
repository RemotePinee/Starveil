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
        _loadedImage = State(initialValue: PosterImageMemoryCache.shared.image(for: urlString))
    }

    public var body: some View {
        Color.clear
            .background(theme.surfaceCard)
            .overlay {
                if let loadedImage {
                    platformImageView(loadedImage)
                        .resizable()
                        .scaledToFill()
                        .transition(.opacity)
                }
            }
            .clipped()
            .clipShape(RoundedRectangle(cornerRadius: cornerRadius, style: .continuous))
            .task(id: urlString) {
                if let hit = PosterImageMemoryCache.shared.image(for: urlString) {
                    if loadedImage !== hit { loadedImage = hit }
                    return
                }
                let fetched = await PosterImageLoader.shared.load(urlString: urlString)
                withAnimation(.easeOut(duration: 0.18)) {
                    loadedImage = fetched?.value
                }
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
        _blurredImage = State(initialValue: PosterImageMemoryCache.shared.blurred(for: urlString))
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
                if let hit = PosterImageMemoryCache.shared.blurred(for: urlString) {
                    if blurredImage !== hit { blurredImage = hit }
                    return
                }
                blurredImage = await PosterImageLoader.shared.loadBlurred(urlString: urlString)?.value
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

/// 解码结果跨隔离传递的载体。
/// `NSImage` 不是 `Sendable`，而解码在 `PosterImageLoader` actor 里完成、只在主线程渲染，
/// 用一个显式盒子把所有权转移讲清楚（否则新工具链会把这条路径判成数据竞争）。
private struct LoadedImage: @unchecked Sendable {
    let value: PlatformImage
}

/// 从已缓存的海报图提取四象限氛围色板（零重复网络请求）。
public enum StarveilArtworkAmbient {
    public static func palette(for urlString: String) async -> AmbientPalette? {
        #if canImport(UIKit)
        guard let loaded = await PosterImageLoader.shared.load(urlString: urlString) else {
            return nil
        }
        let image = loaded.value
        return await Task.detached(priority: .utility) {
            image.extractAmbientPalette()
        }.value
        #else
        return nil
        #endif
    }
}

private final class PosterImageMemoryCache: @unchecked Sendable {
    static let shared = PosterImageMemoryCache()

    private let images = NSCache<NSString, PlatformImage>()
    private let blurredImages = NSCache<NSString, PlatformImage>()

    private init() {
        images.countLimit = 240
        blurredImages.countLimit = 48
    }

    func image(for urlString: String) -> PlatformImage? {
        let key = urlString.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !key.isEmpty else { return nil }
        return images.object(forKey: key as NSString)
    }

    func storeImage(_ image: PlatformImage, for key: String) {
        images.setObject(image, forKey: key as NSString)
    }

    func blurred(for urlString: String) -> PlatformImage? {
        let key = urlString.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !key.isEmpty else { return nil }
        return blurredImages.object(forKey: key as NSString)
    }

    func storeBlurred(_ image: PlatformImage, for key: String) {
        blurredImages.setObject(image, forKey: key as NSString)
    }
}

private actor PosterImageLoader {
    static let shared = PosterImageLoader()

    private let session: URLSession
    private var inFlight: [String: Task<Void, Never>] = [:]

    init() {
        let config = URLSessionConfiguration.default
        config.urlCache = URLCache(memoryCapacity: 32 * 1024 * 1024, diskCapacity: 128 * 1024 * 1024)
        config.requestCachePolicy = .returnCacheDataElseLoad
        self.session = URLSession(configuration: config)
    }

    func load(urlString: String) async -> LoadedImage? {
        let trimmed = urlString.trimmingCharacters(in: .whitespacesAndNewlines)
        if let cached = PosterImageMemoryCache.shared.image(for: trimmed) {
            return LoadedImage(value: cached)
        }
        if let existing = inFlight[trimmed] {
            await existing.value
            return PosterImageMemoryCache.shared.image(for: trimmed).map(LoadedImage.init(value:))
        }
        guard let url = URL(string: trimmed), url.scheme?.lowercased() == "https" else {
            return nil
        }
        let session = self.session
        let task = Task<Void, Never> {
            guard let (data, _) = try? await session.data(from: url) else {
                return
            }
            #if canImport(UIKit)
            let decoded = await Task.detached(priority: .userInitiated) {
                Self.decodeForDisplay(data)
            }.value
            #else
            let decoded = Self.decodeForDisplay(data)
            #endif
            if let decoded {
                PosterImageMemoryCache.shared.storeImage(decoded, for: trimmed)
            }
        }
        inFlight[trimmed] = task
        await task.value
        inFlight[trimmed] = nil
        return PosterImageMemoryCache.shared.image(for: trimmed).map(LoadedImage.init(value:))
    }

    func loadBlurred(urlString: String) async -> LoadedImage? {
        let trimmed = urlString.trimmingCharacters(in: .whitespacesAndNewlines)
        if let cached = PosterImageMemoryCache.shared.blurred(for: trimmed) {
            return LoadedImage(value: cached)
        }
        guard let raw = await load(urlString: trimmed) else { return nil }
        #if canImport(UIKit) && canImport(CoreImage)
        let blurred = await Task.detached(priority: .userInitiated) {
            Self.makeBlurredThumbnail(from: raw.value)
        }.value
        if let blurred {
            PosterImageMemoryCache.shared.storeBlurred(blurred, for: trimmed)
        }
        return LoadedImage(value: blurred ?? raw.value)
        #else
        PosterImageMemoryCache.shared.storeBlurred(raw.value, for: trimmed)
        return raw
        #endif
    }

    private nonisolated static func decodeForDisplay(_ data: Data) -> PlatformImage? {
        #if canImport(UIKit)
        guard let raw = UIImage(data: data) else { return nil }
        return raw.preparingForDisplay() ?? raw
        #else
        return NSImage(data: data)
        #endif
    }

    private nonisolated static func makeBlurredThumbnail(from image: PlatformImage) -> PlatformImage? {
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
        let result = UIImage(cgImage: cgImage)
        return result.preparingForDisplay() ?? result
        #else
        return image
        #endif
    }
}

#if canImport(UIKit) && canImport(CoreImage)
private let blurredCIContext = CIContext(options: [.useSoftwareRenderer: false])
#endif

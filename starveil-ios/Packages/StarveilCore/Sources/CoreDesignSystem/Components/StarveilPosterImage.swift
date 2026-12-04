import SwiftUI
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
}

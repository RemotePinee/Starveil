import SwiftUI
#if canImport(UIKit)
import UIKit
#elseif canImport(AppKit)
import AppKit
#endif

/// 与安卓/Web 共用的头像组件：
/// - 未登录：液态玻璃圆球 + 极简人像剪影，清晰表达游客态；
/// - 已登录无自定义头像：展示随包 `default_avatar.webp` 默认头像；
/// - 已登录有远程头像：铺远程图，加载前以 `default_avatar.webp` 兜底。
public struct StarveilAvatarView: View {
    @Environment(\.starveilTheme) private var theme
    private let urlString: String
    private let isLoggedIn: Bool
    private let size: CGFloat

    public init(urlString: String = "", isLoggedIn: Bool = true, size: CGFloat = 40) {
        self.urlString = urlString
        self.isLoggedIn = isLoggedIn
        self.size = size
    }

    public var body: some View {
        if isLoggedIn {
            signedInAvatar
        } else {
            guestAvatar
        }
    }

    private var guestAvatar: some View {
        Image(systemName: "person.fill")
            .font(.system(size: size * 0.43, weight: .medium))
            .foregroundStyle(theme.onImageSubtle)
            .frame(width: size, height: size)
            .contentShape(Circle())
            .starveilGlassCircle()
    }

    private var signedInAvatar: some View {
        ZStack {
            defaultAvatarImage
            if isRemoteURL {
                StarveilPosterImage(urlString: urlString, cornerRadius: size / 2)
            }
        }
        .frame(width: size, height: size)
        .clipShape(Circle())
        .overlay(Circle().strokeBorder(theme.glassBorder, lineWidth: 1))
    }

    private var isRemoteURL: Bool {
        let trimmed = urlString.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        return trimmed.hasPrefix("https://")
    }

    @ViewBuilder
    private var defaultAvatarImage: some View {
        if let image = DefaultAvatarLoader.load() {
            #if canImport(UIKit)
            Image(uiImage: image)
                .resizable()
                .scaledToFill()
            #else
            Image(nsImage: image)
                .resizable()
                .scaledToFill()
            #endif
        } else {
            Circle()
                .fill(theme.brandGradient)
                .overlay(
                    Image(systemName: "person.fill")
                        .font(.system(size: size * 0.45, weight: .semibold))
                        .foregroundStyle(theme.onPrimary)
                )
        }
    }
}

@MainActor
private enum DefaultAvatarLoader {
    #if canImport(UIKit)
    private static let cached: UIImage? = {
        let url = Bundle.module.url(forResource: "default_avatar", withExtension: "webp", subdirectory: "Brand")
            ?? Bundle.module.url(forResource: "default_avatar", withExtension: "webp")
        guard let url, let data = try? Data(contentsOf: url), let raw = UIImage(data: data) else { return nil }
        return raw.preparingForDisplay() ?? raw
    }()

    static func load() -> UIImage? { cached }
    #else
    private static let cached: NSImage? = {
        let url = Bundle.module.url(forResource: "default_avatar", withExtension: "webp", subdirectory: "Brand")
            ?? Bundle.module.url(forResource: "default_avatar", withExtension: "webp")
        guard let url, let data = try? Data(contentsOf: url) else { return nil }
        return NSImage(data: data)
    }()

    static func load() -> NSImage? { cached }
    #endif
}

import SwiftUI

/// 直投广告素材（设计系统层只认展示字段，领域模型 `DirectAdSlot` 由 feature 层映射进来）。
public struct StarveilAdCreative: Sendable, Equatable {
    public let image: String
    public let targetURL: URL?
    public let title: String
    public let subtitle: String
    public let displaySeconds: Int

    public init(image: String, targetURL: URL?, title: String, subtitle: String, displaySeconds: Int) {
        self.image = image
        self.targetURL = targetURL
        self.title = title
        self.subtitle = subtitle
        self.displaySeconds = max(displaySeconds, 1)
    }
}

/// 自建素材直投开屏广告浮层（全出血图片 + 右上液态玻璃倒计时跳过胶囊 + 安全外链跳转）。
public struct StarveilDirectSplashAdOverlay: View {
    @Environment(\.starveilTheme) private var theme
    @Environment(\.openURL) private var openURL
    let slot: StarveilAdCreative
    let onDismiss: () -> Void

    @State private var remaining: Int

    public init(slot: StarveilAdCreative, onDismiss: @escaping () -> Void) {
        self.slot = slot
        self.onDismiss = onDismiss
        self._remaining = State(initialValue: slot.displaySeconds)
    }

    public var body: some View {
        ZStack {
            theme.onImageSurface.ignoresSafeArea()
            StarveilPosterImage(urlString: slot.image, cornerRadius: 0)
                .ignoresSafeArea()
                .contentShape(Rectangle())
                .onTapGesture {
                    if let target = slot.targetURL { openURL(target) }
                }

            VStack {
                HStack {
                    adBadge
                    Spacer()
                    Button(action: onDismiss) {
                        Text("跳过 \(max(remaining, 0))s")
                            .font(.caption.weight(.semibold))
                            .monospacedDigit()
                            .foregroundStyle(theme.onImage)
                            .padding(.horizontal, DesignSpacingToken.sm)
                            .padding(.vertical, DesignSpacingToken.xs)
                            .starveilGlassCapsule()
                    }
                    .buttonStyle(.plain)
                }
                .padding(.horizontal, DesignSpacingToken.lg)
                .padding(.top, DesignSpacingToken.md)

                Spacer()

                if !slot.title.isEmpty {
                    Text(slot.title)
                        .font(.subheadline.weight(.semibold))
                        .foregroundStyle(theme.onImage)
                        .padding(.horizontal, DesignSpacingToken.md)
                        .padding(.vertical, DesignSpacingToken.xs)
                        .starveilGlassCapsule()
                        .padding(.bottom, DesignSpacingToken.xxl)
                }
            }
        }
        .task {
            while remaining > 0 {
                try? await Task.sleep(for: .seconds(1))
                guard !Task.isCancelled else { return }
                remaining -= 1
            }
            onDismiss()
        }
    }

    private var adBadge: some View {
        Text("推广")
            .font(.caption2.weight(.semibold))
            .foregroundStyle(theme.onImageSubtle)
            .padding(.horizontal, DesignSpacingToken.xs)
            .padding(.vertical, DesignSpacingToken.xxs)
            .starveilGlassCapsule()
    }
}

/// 自建素材直投信息流 / 横幅广告卡片（iOS 26 液态玻璃质感 + 右上「推广」微标）。
public struct StarveilDirectAdCard: View {
    @Environment(\.starveilTheme) private var theme
    @Environment(\.openURL) private var openURL
    let slot: StarveilAdCreative

    public init(slot: StarveilAdCreative) {
        self.slot = slot
    }

    public var body: some View {
        Button {
            if let target = slot.targetURL { openURL(target) }
        } label: {
            VStack(alignment: .leading, spacing: DesignSpacingToken.xs) {
                ZStack(alignment: .topTrailing) {
                    StarveilPosterImage(urlString: slot.image, cornerRadius: AppShape.md)
                        .frame(maxWidth: .infinity)
                        .aspectRatio(16 / 9, contentMode: .fill)
                        .clipped()
                    Text("推广")
                        .font(.caption2.weight(.semibold))
                        .foregroundStyle(theme.onImageSubtle)
                        .padding(.horizontal, DesignSpacingToken.xs)
                        .padding(.vertical, DesignSpacingToken.xxs)
                        .starveilGlassCapsule()
                        .padding(DesignSpacingToken.xs)
                }
                .clipShape(RoundedRectangle(cornerRadius: AppShape.md, style: .continuous))

                if !slot.title.isEmpty || !slot.subtitle.isEmpty {
                    VStack(alignment: .leading, spacing: DesignSpacingToken.xxs) {
                        if !slot.title.isEmpty {
                            Text(slot.title)
                                .font(.subheadline.weight(.semibold))
                                .foregroundStyle(theme.onImage)
                                .lineLimit(1)
                        }
                        if !slot.subtitle.isEmpty {
                            Text(slot.subtitle)
                                .font(.caption)
                                .foregroundStyle(theme.onImageFaint)
                                .lineLimit(1)
                        }
                    }
                    .padding(.horizontal, DesignSpacingToken.xs)
                    .padding(.bottom, DesignSpacingToken.xxs)
                }
            }
            .padding(DesignSpacingToken.xs)
            .contentShape(RoundedRectangle(cornerRadius: AppShape.xl, style: .continuous))
            .starveilLiquidGlassSurface(cornerRadius: AppShape.xl, interactive: true)
        }
        .buttonStyle(StarveilCardPressStyle())
    }
}

/// 播放器暂停直投贴片广告（居中液态玻璃卡片 + 倒计时关闭按钮）。
public struct StarveilPauseAdOverlay: View {
    @Environment(\.starveilTheme) private var theme
    @Environment(\.openURL) private var openURL
    let slot: StarveilAdCreative
    let onClose: () -> Void

    @State private var remaining: Int

    public init(slot: StarveilAdCreative, onClose: @escaping () -> Void) {
        self.slot = slot
        self.onClose = onClose
        self._remaining = State(initialValue: slot.displaySeconds)
    }

    public var body: some View {
        VStack(spacing: DesignSpacingToken.xs) {
            ZStack(alignment: .topTrailing) {
                StarveilPosterImage(urlString: slot.image, cornerRadius: AppShape.md)
                    .frame(width: 260, height: 146)
                    .contentShape(Rectangle())
                    .onTapGesture {
                        if let target = slot.targetURL { openURL(target) }
                    }
                Button {
                    if remaining <= 0 { onClose() }
                } label: {
                    Text(remaining > 0 ? "\(remaining)s" : "关闭")
                        .font(.caption2.weight(.semibold))
                        .monospacedDigit()
                        .foregroundStyle(theme.onImage)
                        .padding(.horizontal, DesignSpacingToken.xs)
                        .padding(.vertical, DesignSpacingToken.xxs)
                        .starveilGlassCapsule()
                }
                .buttonStyle(.plain)
                .disabled(remaining > 0)
                .padding(DesignSpacingToken.xs)
            }
            if !slot.title.isEmpty {
                Text(slot.title)
                    .font(.caption.weight(.semibold))
                    .foregroundStyle(theme.onImage)
                    .lineLimit(1)
                    .frame(maxWidth: 248)
            }
        }
        .padding(DesignSpacingToken.xs)
        .starveilSmokedLiquidGlassRect(cornerRadius: AppShape.lg)
        .task {
            while remaining > 0 {
                try? await Task.sleep(for: .seconds(1))
                guard !Task.isCancelled else { return }
                remaining -= 1
            }
        }
    }
}

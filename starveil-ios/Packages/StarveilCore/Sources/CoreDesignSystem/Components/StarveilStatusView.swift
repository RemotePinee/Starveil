import SwiftUI

/// 通用空态与错误重试视图（对齐 iOS 26 原生无边框留白美学，直接悬浮于极光画布之上）。
public struct StarveilStatusView: View {
    @Environment(\.starveilTheme) private var theme
    private let systemImage: String?
    private let title: String
    private let message: String
    private let retryTitle: String?
    private let onRetry: (() -> Void)?

    public init(
        title: String,
        message: String,
        systemImage: String? = nil,
        retryTitle: String? = nil,
        onRetry: (() -> Void)? = nil
    ) {
        self.systemImage = systemImage
        self.title = title
        self.message = message
        self.retryTitle = retryTitle
        self.onRetry = onRetry
    }

    public var body: some View {
        VStack(spacing: DesignSpacingToken.md) {
            if let systemImage {
                Image(systemName: systemImage)
                    .font(.system(size: 28, weight: .light))
                    .symbolRenderingMode(.hierarchical)
                    .foregroundStyle(theme.onImage.opacity(0.86))
                    .frame(width: 68, height: 68)
                    .starveilGlassCircle(clear: true)
                    .padding(.bottom, DesignSpacingToken.xxs)
            }

            VStack(spacing: DesignSpacingToken.xs) {
                Text(title)
                    .font(.title3.weight(.semibold))
                    .foregroundStyle(theme.onImage)
                    .multilineTextAlignment(.center)
                Text(message)
                    .font(.subheadline)
                    .foregroundStyle(theme.onImageFaint)
                    .multilineTextAlignment(.center)
                    .frame(maxWidth: 260)
            }

            if let retryTitle, let onRetry {
                Button(retryTitle, action: onRetry)
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(theme.ctaForeground)
                    .padding(.horizontal, DesignSpacingToken.xl)
                    .frame(height: 44)
                    .background(theme.ctaBackground, in: Capsule())
                    .buttonStyle(StarveilButtonPressStyle())
                    .padding(.top, DesignSpacingToken.xs)
            }
        }
        .padding(.horizontal, DesignSpacingToken.xl)
        .offset(y: -24)
    }
}

/// 滚屏式状态提示条：新状态自下而上滚入，旧状态被向上推出并经上下软边遮罩渐隐，绝不遮挡画面中心或阻挡交互。
public struct StarveilRollingStatusTicker: View {
    @Environment(\.starveilTheme) private var theme
    private let statusText: String?
    private let transitionKey: String
    private let showsSpinner: Bool
    private let alignment: Alignment

    public init(
        statusText: String?,
        transitionKey: String? = nil,
        showsSpinner: Bool = true,
        alignment: Alignment = .leading
    ) {
        self.statusText = statusText
        self.transitionKey = transitionKey ?? (statusText ?? "")
        self.showsSpinner = showsSpinner
        self.alignment = alignment
    }

    public var body: some View {
        ZStack(alignment: alignment) {
            if let text = statusText, !text.isEmpty {
                HStack(spacing: 6) {
                    if showsSpinner {
                        ProgressView()
                            .controlSize(.mini)
                            .tint(theme.onImage.opacity(0.92))
                    }
                    Text(text)
                        .font(.caption.weight(.medium))
                        .foregroundStyle(theme.onImage.opacity(0.92))
                        .shadow(color: theme.onImageSurface.opacity(0.65), radius: 2, y: 1)
                        .lineLimit(1)
                }
                .id(transitionKey)
                .transition(
                    .asymmetric(
                        insertion: .offset(y: 18)
                            .combined(with: .opacity)
                            .combined(with: .scale(scale: 0.95, anchor: .leading)),
                        removal: .offset(y: -18)
                            .combined(with: .opacity)
                            .combined(with: .scale(scale: 0.95, anchor: .leading))
                    )
                )
            }
        }
        .frame(maxWidth: .infinity, alignment: alignment)
        .frame(height: 22)
        .clipped()
        .mask(
            LinearGradient(
                stops: [
                    .init(color: Color.clear, location: 0.0),
                    .init(color: theme.onImage, location: 0.22),
                    .init(color: theme.onImage, location: 0.78),
                    .init(color: Color.clear, location: 1.0)
                ],
                startPoint: .top,
                endPoint: .bottom
            )
        )
        .animation(.spring(response: 0.38, dampingFraction: 0.86), value: transitionKey)
        .allowsHitTesting(false)
    }
}

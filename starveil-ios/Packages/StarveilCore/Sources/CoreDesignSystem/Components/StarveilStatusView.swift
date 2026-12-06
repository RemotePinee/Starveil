import SwiftUI

/// 通用空态与错误重试视图。
public struct StarveilStatusView: View {
    @Environment(\.starveilTheme) private var theme
    private let title: String
    private let message: String
    private let retryTitle: String?
    private let onRetry: (() -> Void)?

    public init(
        title: String,
        message: String,
        retryTitle: String? = nil,
        onRetry: (() -> Void)? = nil
    ) {
        self.title = title
        self.message = message
        self.retryTitle = retryTitle
        self.onRetry = onRetry
    }

    public var body: some View {
        VStack(spacing: DesignSpacingToken.sm) {
            Text(title)
                .font(.headline)
                .foregroundStyle(theme.textPrimary)
            Text(message)
                .font(.subheadline)
                .foregroundStyle(theme.textMuted)
                .multilineTextAlignment(.center)
            if let retryTitle, let onRetry {
                StarveilPrimaryButton(retryTitle, action: onRetry)
            }
        }
        .padding(DesignSpacingToken.lg)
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

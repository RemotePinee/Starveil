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

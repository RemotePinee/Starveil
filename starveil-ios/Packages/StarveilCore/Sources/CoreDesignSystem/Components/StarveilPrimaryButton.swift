import SwiftUI

/// Starveil 主按钮原子组件，完全绑定主题与间距/圆角令牌。
public struct StarveilPrimaryButton: View {
    @Environment(\.starveilTheme) private var theme
    private let title: String
    private let action: () -> Void

    public init(_ title: String, action: @escaping () -> Void) {
        self.title = title
        self.action = action
    }

    public var body: some View {
        Button(action: action) {
            Text(title)
                .font(.headline.weight(.semibold))
                .foregroundStyle(theme.ctaForeground)
                .frame(maxWidth: .infinity)
                .padding(.vertical, DesignSpacingToken.sm)
                .padding(.horizontal, DesignSpacingToken.md)
                .background(theme.ctaBackground, in: Capsule())
        }
        .buttonStyle(.plain)
    }
}

import CoreDesignSystem
import SwiftUI

/// 轻微水平抖动动效（认证或输入校验失败时提供清晰视觉反馈）。
struct AuthShakeEffect: GeometryEffect {
    var travel: CGFloat = 7
    var shakesPerUnit: CGFloat = 3
    var animatableData: CGFloat

    func effectValue(size: CGSize) -> ProjectionTransform {
        let offset = travel * sin(animatableData * .pi * shakesPerUnit)
        return ProjectionTransform(CGAffineTransform(translationX: offset, y: 0))
    }
}

/// 表单分隔细线（左侧缩进对齐输入文本，贴合 iOS 原生分组表单美学）。
struct AuthFieldDivider: View {
    @Environment(\.starveilTheme) private var theme

    var body: some View {
        Rectangle()
            .fill(theme.divider)
            .frame(height: 0.5)
            .padding(.leading, 50)
    }
}

/// 认证弹窗原生容器外观修饰（拖动指示条 + 大圆角 + 交互式收起键盘）。
struct AuthSheetChromeModifier: ViewModifier {
    func body(content: Content) -> some View {
        #if os(iOS)
        if #available(iOS 16.4, *) {
            content
                .presentationDragIndicator(.visible)
                .presentationCornerRadius(32)
                .scrollDismissesKeyboard(.interactively)
        } else {
            content
                .presentationDragIndicator(.visible)
                .scrollDismissesKeyboard(.interactively)
        }
        #else
        content
            .presentationDragIndicator(.visible)
            .scrollDismissesKeyboard(.interactively)
        #endif
    }
}

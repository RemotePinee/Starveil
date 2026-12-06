import CoreDesignSystem
import SwiftUI

/// 开屏品牌动画层：主内容并行挂载预热首帧快照，动画跳过前导空白帧并以后台解码零阻塞播完后平滑淡出。
struct StarveilSplashOverlay: View {
    @Environment(\.starveilTheme) private var theme
    @Environment(\.colorScheme) private var colorScheme
    @Binding var isVisible: Bool
    @Binding var isContentReady: Bool
    @State private var opacity = 1.0

    var body: some View {
        if isVisible {
            ZStack {
                theme.background.ignoresSafeArea()
                StarveilLottieView(
                    assetName: colorScheme == .dark ? "splash_loading" : "splash_loading_light",
                    loop: false,
                    speed: 1.35,
                    startFrameOffset: 6
                )
                .frame(width: IconSize.xxl * 4.6, height: IconSize.xxl * 4.6)
            }
            .opacity(opacity)
            .allowsHitTesting(opacity > 0.05)
            .task {
                isContentReady = true
                try? await Task.sleep(for: .milliseconds(820))
                withAnimation(.easeOut(duration: 0.24)) {
                    opacity = 0
                }
                try? await Task.sleep(for: .milliseconds(260))
                isVisible = false
            }
        }
    }
}

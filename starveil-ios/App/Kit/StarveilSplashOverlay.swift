import CoreDesignSystem
import SwiftUI

/// 开屏品牌动画层：对齐安卓 SplashBrandLayer，独占首屏帧率播放 splash_loading 后平滑淡出。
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
                    speed: 1.0
                )
                .frame(width: IconSize.xxl * 4.6, height: IconSize.xxl * 4.6)
            }
            .opacity(opacity)
            .task {
                try? await Task.sleep(nanoseconds: 1_100_000_000)
                isContentReady = true
                try? await Task.sleep(nanoseconds: 350_000_000)
                withAnimation(.easeOut(duration: 0.28)) {
                    opacity = 0
                }
                try? await Task.sleep(nanoseconds: 300_000_000)
                isVisible = false
            }
        }
    }
}

import CoreDesignSystem
import SwiftUI

/// 开屏品牌动画层：先独占首帧预解码并冻结底层动画，完整播完品牌动效后再平滑淡出；期间后台挂载主内容，零卡顿不截断。
struct StarveilSplashOverlay: View {
    @Environment(\.starveilTheme) private var theme
    @Environment(\.colorScheme) private var colorScheme
    @Binding var isVisible: Bool
    @Binding var isContentReady: Bool
    @State private var isLottieReady = false
    @State private var opacity = 1.0
    @State private var didCoverMotion = false

    private var assetName: String {
        colorScheme == .dark ? "splash_loading" : "splash_loading_light"
    }

    var body: some View {
        if isVisible {
            ZStack {
                theme.background.ignoresSafeArea()
                if isLottieReady {
                    StarveilLottieView(
                        assetName: assetName,
                        loop: false,
                        speed: 1.85,
                        startFrameOffset: 6,
                        respectsBackgroundCover: false
                    )
                    .frame(width: IconSize.xxl * 4.6, height: IconSize.xxl * 4.6)
                }
            }
            .opacity(opacity)
            .allowsHitTesting(opacity > 0.05)
            .task {
                await runSplashSequence()
            }
            .onDisappear {
                releaseMotionCoverIfNeeded()
            }
        }
    }

    private func runSplashSequence() async {
        if !didCoverMotion {
            didCoverMotion = true
            BackgroundMotion.shared.cover()
        }
        if !StarveilLottieView.isPreloaded(named: assetName) {
            await StarveilLottieView.preload(named: assetName)
        }
        guard !Task.isCancelled else { return }
        isLottieReady = true
        // 前 1140ms 独占主线程与渲染管线，让 1.85x 品牌动画（t=6..66）以原生 60/120Hz 完整播完弹跳回稳，零首页挂载打断。
        try? await Task.sleep(for: .milliseconds(1140))
        // Logo 定格静止期间静默挂载首页并铺好缓存首帧，视觉零掉帧。
        isContentReady = true
        try? await Task.sleep(for: .milliseconds(220))
        releaseMotionCoverIfNeeded()
        withAnimation(.easeOut(duration: 0.24)) {
            opacity = 0
        }
        try? await Task.sleep(for: .milliseconds(250))
        isVisible = false
    }

    private func releaseMotionCoverIfNeeded() {
        guard didCoverMotion else { return }
        didCoverMotion = false
        BackgroundMotion.shared.uncover()
    }
}

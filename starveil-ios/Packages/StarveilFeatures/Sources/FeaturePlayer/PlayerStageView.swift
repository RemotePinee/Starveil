import CoreDesignSystem
import CoreModel
import StarveilData
import SwiftUI

/// JellyGo `JellyGoPlayerView` 1:1 复刻：全屏无边画布 + 双击 ±10s 累加 + 长按 2× + 液态玻璃控件。
public struct PlayerStageView: View {
    @Environment(\.starveilTheme) private var theme
    @StateObject private var viewModel: PlayerViewModel
    @State private var chromeVisible = true
    @State private var showDanmuSheet = false
    @State private var danmuDraft = ""
    @State private var seekAccumulator = 0
    @State private var seekFeedbackTask: Task<Void, Never>?
    @State private var isSpeedBoosting = false
    @State private var savedRateBeforeBoost: Float = 1.0

    private let target: PlaybackTarget
    private let onBack: () -> Void
    private let onOpenVip: () -> Void

    public init(
        target: PlaybackTarget,
        repository: VodPlaybackRepository? = nil,
        onBack: @escaping () -> Void = {},
        onOpenVip: @escaping () -> Void = {}
    ) {
        self.target = target
        self.onBack = onBack
        self.onOpenVip = onOpenVip
        _viewModel = StateObject(wrappedValue: PlayerViewModel(repository: repository))
    }

    public var body: some View {
        ZStack {
            theme.onImageSurface.ignoresSafeArea()
            PlayerVideoLayerView(player: viewModel.engine.player)
                .ignoresSafeArea()
            DanmuCanvasView(items: viewModel.activeDanmuItems(at: viewModel.currentSeconds))
                .allowsHitTesting(false)
            gestureCatcher
            statusBadges
            PlayerChromeOverlay(
                viewModel: viewModel,
                title: target.vodName,
                subtitle: target.episode.name,
                isVisible: chromeVisible,
                onBack: onBack,
                onOpenDanmuComposer: { showDanmuSheet = true }
            )
            if viewModel.isPaywallBlocked {
                paywallOverlay
            }
        }
        .onAppear { BackgroundMotion.shared.cover() }
        .onDisappear {
            seekFeedbackTask?.cancel()
            BackgroundMotion.shared.uncover()
            viewModel.stop()
        }
        .task(id: target) { await viewModel.load(target: target) }
        .sheet(isPresented: $showDanmuSheet) { danmuSheet }
    }

    private var gestureCatcher: some View {
        GeometryReader { geo in
            HStack(spacing: 0) {
                Color.clear
                    .contentShape(Rectangle())
                    .onTapGesture(count: 2) { triggerDoubleTapSeek(-10) }
                    .onTapGesture { toggleChrome() }
                Color.clear
                    .contentShape(Rectangle())
                    .onTapGesture(count: 2) { triggerDoubleTapSeek(10) }
                    .onTapGesture { toggleChrome() }
            }
            .frame(width: geo.size.width, height: geo.size.height)
            .onLongPressGesture(
                minimumDuration: 0.45,
                pressing: { pressing in handleSpeedBoost(pressing: pressing) },
                perform: {}
            )
        }
        .ignoresSafeArea()
    }

    @ViewBuilder
    private var statusBadges: some View {
        if viewModel.isBuffering {
            ProgressView()
                .controlSize(.large)
                .tint(theme.onImage)
        }
        if let error = viewModel.errorMessage {
            Text(error)
                .font(.caption.weight(.medium))
                .foregroundStyle(theme.onImage)
                .padding(.horizontal, 16)
                .padding(.vertical, 8)
                .starveilGlassCapsule(clear: true)
        }
        if seekAccumulator != 0 {
            let prefix = seekAccumulator > 0 ? "+" : ""
            HStack(spacing: 6) {
                Image(systemName: seekAccumulator > 0 ? "goforward.10" : "gobackward.10")
                Text("\(prefix)\(seekAccumulator)秒")
            }
            .font(.subheadline.weight(.bold))
            .foregroundStyle(theme.onImage)
            .padding(.horizontal, 18)
            .padding(.vertical, 10)
            .starveilGlassCapsule(clear: true)
            .transition(.scale.combined(with: .opacity))
        }
        if isSpeedBoosting {
            VStack {
                HStack(spacing: 6) {
                    Image(systemName: "forward.fill")
                    Text("2× 倍速播放中")
                }
                .font(.caption.weight(.bold))
                .foregroundStyle(theme.onImage)
                .padding(.horizontal, 14)
                .padding(.vertical, 7)
                .starveilGlassCapsule(clear: true)
                .padding(.top, 20)
                Spacer()
            }
            .allowsHitTesting(false)
        }
    }

    private func toggleChrome() {
        withAnimation(.easeInOut(duration: 0.22)) {
            chromeVisible.toggle()
        }
    }

    private func triggerDoubleTapSeek(_ delta: Int) {
        viewModel.seekBy(deltaSeconds: Double(delta))
        withAnimation(.spring(response: 0.25, dampingFraction: 0.78)) {
            seekAccumulator = (seekAccumulator * delta >= 0) ? (seekAccumulator + delta) : delta
        }
        seekFeedbackTask?.cancel()
        seekFeedbackTask = Task {
            try? await Task.sleep(for: .milliseconds(850))
            guard !Task.isCancelled else { return }
            withAnimation(.easeOut(duration: 0.2)) { seekAccumulator = 0 }
        }
    }

    private func handleSpeedBoost(pressing: Bool) {
        guard viewModel.isPlaying else { return }
        if pressing && !isSpeedBoosting {
            savedRateBeforeBoost = viewModel.playbackSpeed
            isSpeedBoosting = true
            viewModel.engine.player.rate = 2.0
        } else if !pressing && isSpeedBoosting {
            isSpeedBoosting = false
            viewModel.engine.player.rate = savedRateBeforeBoost
        }
    }

    private var paywallOverlay: some View {
        VStack(spacing: 16) {
            Image(systemName: "crown.fill")
                .font(.system(size: 40))
                .foregroundStyle(theme.goldGradient)
            Text((viewModel.trySeeGate?.trySeeSeconds ?? 0) > 0 ? "试看结束" : TrySeeCopy.title)
                .font(.title3.weight(.bold))
                .foregroundStyle(theme.onImage)
            Text("开通会员解锁完整剧集与高清线路")
                .font(.subheadline)
                .foregroundStyle(theme.onImageSubtle)
            StarveilCinemaCTAButton("立即开通会员", systemImage: "crown.fill", horizontalPadding: 36) {
                onBack()
                onOpenVip()
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(theme.onImageSurface.opacity(0.92).ignoresSafeArea())
    }

    private var danmuSheet: some View {
        VStack(alignment: .leading, spacing: 16) {
            HStack {
                Text("发送弹幕")
                    .font(.headline.weight(.bold))
                    .foregroundStyle(theme.textPrimary)
                Spacer()
                Button("取消") { showDanmuSheet = false }
                    .font(.subheadline)
                    .foregroundStyle(theme.textMuted)
            }
            TextField("发一条弹幕吐槽一下…", text: $danmuDraft)
                .textFieldStyle(.plain)
                .padding(.horizontal, 16)
                .padding(.vertical, 12)
                .starveilGlassCapsule()
                .foregroundStyle(theme.textPrimary)
            StarveilPrimaryButton("发送弹幕") {
                let text = danmuDraft
                danmuDraft = ""
                showDanmuSheet = false
                Task { await viewModel.sendDanmu(text: text, colorHex: "") }
            }
        }
        .padding(DesignSpacingToken.lg)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
        .background(theme.surfaceElevated.ignoresSafeArea())
        .presentationDetents([.height(220)])
        .presentationDragIndicator(.visible)
    }
}

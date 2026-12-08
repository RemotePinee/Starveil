import CoreDesignSystem
import CoreModel
import StarveilData
import SwiftUI

/// JellyGo `JellyGoPlayerView` 1:1 复刻：正剧单阶段横屏 + 安卓规格对齐 60fps 弹幕与设置面板 + AirPlay 投屏抽屉 + 三能力位付费墙 + 激励广告 + 选集抽屉。
public struct PlayerStageView: View {
    @Environment(\.starveilTheme) private var theme
    @Environment(\.starveilLoginPrompt) private var loginPrompt
    @Environment(\.starveilDismissLandscape) private var dismissLandscape
    @StateObject private var viewModel: PlayerViewModel
    @StateObject private var danmuPrefs = DanmuPreferences()
    @State private var chromeVisible = true
    @State private var showDanmuPanel = false
    @State private var showEpisodeDrawer = false
    @State private var showCastDrawer = false
    @State private var danmuDraft = ""
    @State private var seekAccumulator = 0
    @State private var seekFeedbackTask: Task<Void, Never>?
    @State private var isSpeedBoosting = false
    @State private var savedRateBeforeBoost: Float = 1.0
    @State private var isClosing = false
    @State private var pauseAdDismissed = false

    private let target: PlaybackTarget
    private let pauseAd: DirectAdSlot?
    private let onBack: @MainActor @Sendable () -> Void
    private let onOpenVip: @MainActor @Sendable () -> Void

    public init(
        target: PlaybackTarget,
        repository: VodPlaybackRepository? = nil,
        pauseAd: DirectAdSlot? = nil,
        onBack: @escaping @MainActor @Sendable () -> Void = {},
        onOpenVip: @escaping @MainActor @Sendable () -> Void = {}
    ) {
        self.target = target
        self.pauseAd = pauseAd
        self.onBack = onBack
        self.onOpenVip = onOpenVip
        _viewModel = StateObject(wrappedValue: PlayerViewModel(repository: repository))
    }

    private var currentTarget: PlaybackTarget { viewModel.activeTarget ?? target }

    private var danmuDisplayConfig: DanmuDisplayConfig {
        DanmuDisplayConfig(
            fontScale: danmuPrefs.fontScale,
            laneCount: danmuPrefs.laneCount,
            areaFraction: danmuPrefs.areaFraction,
            opacity: danmuPrefs.opacity
        )
    }

    public var body: some View {
        ZStack {
            theme.onImageSurface.ignoresSafeArea()
            PlayerVideoLayerView(player: viewModel.engine.player)
                .ignoresSafeArea()
            DanmuCanvasView(
                items: viewModel.danmuList,
                enabled: viewModel.danmuEnabled,
                isPlaying: viewModel.isPlaying,
                baseSeconds: viewModel.currentSeconds,
                tickDate: viewModel.lastTickDate,
                playbackSpeed: Double(isSpeedBoosting ? 2.0 : viewModel.playbackSpeed),
                displayConfig: danmuDisplayConfig
            )
            gestureCatcher
            statusBadges
            PlayerChromeOverlay(
                viewModel: viewModel,
                title: currentTarget.vodName,
                subtitle: currentTarget.episode.name,
                isVisible: chromeVisible && !showDanmuPanel && !showCastDrawer && !showEpisodeDrawer,
                showEpisodesButton: currentTarget.allSources.count > 1 || currentTarget.source.episodes.count > 1,
                onBack: { dismissPlayer() },
                onOpenCast: {
                    withAnimation(.easeOut(duration: 0.2)) { showCastDrawer = true }
                },
                onOpenDanmuComposer: {
                    withAnimation(.easeOut(duration: 0.2)) { showDanmuPanel = true }
                },
                onOpenEpisodes: {
                    withAnimation(.easeOut(duration: 0.2)) { showEpisodeDrawer = true }
                }
            )
            overlayModals
        }
        #if os(iOS)
        .statusBarHidden(true)
        #endif
        .onAppear {
            BackgroundMotion.shared.cover()
        }
        .onDisappear {
            seekFeedbackTask?.cancel()
            BackgroundMotion.shared.uncover()
            viewModel.stop()
        }
        .onChange(of: viewModel.isPlaying) { playing in
            if playing { pauseAdDismissed = false }
        }
        .task(id: target) { await viewModel.load(target: target) }
    }

    private func toggleChrome() {
        withAnimation(.easeInOut(duration: 0.22)) { chromeVisible.toggle() }
    }

    private func dismissPlayer(afterDismiss: (@MainActor @Sendable () -> Void)? = nil) {
        guard !isClosing else { return }
        isClosing = true
        chromeVisible = false
        viewModel.stop()
        dismissLandscape(then: {
            onBack()
            afterDismiss?()
        })
    }
}

private extension PlayerStageView {
    @ViewBuilder
    var overlayModals: some View {
        if showEpisodeDrawer {
            PlayerEpisodeDrawer(
                target: currentTarget,
                onSelect: { srcIdx, epIdx in
                    Task { await viewModel.switchEpisode(sourceIndex: srcIdx, episodeIndex: epIdx) }
                },
                onClose: { withAnimation(.easeOut(duration: 0.2)) { showEpisodeDrawer = false } }
            )
            .transition(.move(edge: .trailing).combined(with: .opacity))
            .zIndex(15)
        }
        if showCastDrawer {
            PlayerCastDrawer(
                player: viewModel.engine.player,
                title: currentTarget.vodName,
                subtitle: currentTarget.episode.name,
                streamURL: viewModel.activeStreamURL,
                onClose: { withAnimation(.easeOut(duration: 0.2)) { showCastDrawer = false } }
            )
            .transition(.move(edge: .trailing).combined(with: .opacity))
            .zIndex(16)
        }
        if showDanmuPanel {
            PlayerDanmuPanel(
                prefs: danmuPrefs,
                draft: $danmuDraft,
                isSending: viewModel.isSendingDanmu,
                onSend: { text, hex, type in
                    Task { await submitDanmu(text: text, hex: hex, type: type) }
                },
                onClose: { withAnimation(.easeOut(duration: 0.2)) { showDanmuPanel = false } }
            )
            .transition(.move(edge: .bottom).combined(with: .opacity))
            .zIndex(18)
        }
        paywallAndAdModals
    }

    @ViewBuilder
    var paywallAndAdModals: some View {
        if let pauseAd, pauseAd.isDrawable,
           !viewModel.isPlaying, !viewModel.isBuffering,
           !viewModel.isPaywallBlocked, viewModel.activeAdSession == nil,
           viewModel.errorMessage == nil, !pauseAdDismissed,
           viewModel.durationSeconds > 0 {
            StarveilPauseAdOverlay(slot: pauseAd.creative) {
                pauseAdDismissed = true
            }
            .zIndex(14)
        }
        if viewModel.isPaywallBlocked {
            PlayerPaywallOverlay(
                gate: viewModel.trySeeGate,
                isUnlocking: viewModel.isUnlocking,
                onOpenVip: { dismissPlayer(afterDismiss: onOpenVip) },
                onUnlockPoints: { Task { await handleUnlockWithPoints() } },
                onWatchAd: { Task { await handleWatchRewardAd() } },
                onClose: { dismissPlayer() }
            )
            .zIndex(20)
        }
        if let session = viewModel.activeAdSession {
            PlayerRewardAdOverlay(
                session: session,
                onReportProgress: { sec in
                    await viewModel.reportRewardAdProgress(token: session.token, positionSeconds: sec)
                },
                onComplete: {
                    await viewModel.completeRewardAd(token: session.token)
                },
                onCancel: {
                    viewModel.activeAdSession = nil
                }
            )
            .zIndex(30)
        }
    }

    @ViewBuilder
    var statusBadges: some View {
        if viewModel.isBuffering {
            ProgressView().controlSize(.large).tint(theme.onImage)
        }
        if let error = viewModel.errorMessage {
            VStack(spacing: 12) {
                Text(error)
                    .font(.caption.weight(.medium))
                    .foregroundStyle(theme.onImage)
                    .multilineTextAlignment(.center)
                Button("重试") {
                    Task { await viewModel.retryCurrent() }
                }
                .font(.caption.weight(.bold))
                .foregroundStyle(theme.ctaForeground)
                .padding(.horizontal, 18)
                .padding(.vertical, 7)
                .background(theme.ctaBackground, in: Capsule())
                .buttonStyle(StarveilButtonPressStyle())
            }
            .padding(.horizontal, 20)
            .padding(.vertical, 14)
            .starveilSmokedLiquidGlassRect(cornerRadius: 18)
        }
        if let toast = viewModel.toastMessage {
            VStack {
                Text(toast)
                    .font(.caption.weight(.semibold))
                    .foregroundStyle(theme.onImage)
                    .padding(.horizontal, 14)
                    .padding(.vertical, 7)
                    .starveilGlassCapsule(clear: true)
                    .padding(.top, 64)
                Spacer()
            }
            .allowsHitTesting(false)
        }
        seekAndSpeedBadges
    }

    @ViewBuilder
    var seekAndSpeedBadges: some View {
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
}

private extension PlayerStageView {
    func triggerDoubleTapSeek(_ delta: Int) {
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

    func handleSpeedBoost(pressing: Bool) {
        if !pressing {
            if isSpeedBoosting {
                isSpeedBoosting = false
                if viewModel.isPlaying {
                    viewModel.engine.player.rate = savedRateBeforeBoost
                }
            }
            return
        }
        guard viewModel.isPlaying, !isSpeedBoosting else { return }
        savedRateBeforeBoost = viewModel.playbackSpeed
        isSpeedBoosting = true
        viewModel.engine.player.rate = 2.0
    }

    var gestureCatcher: some View {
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

    func submitDanmu(text: String, hex: String, type: Int) async {
        switch await viewModel.sendDanmu(text: text, colorHex: hex, type: type) {
        case .succeeded:
            danmuDraft = ""
            withAnimation(.easeOut(duration: 0.2)) { showDanmuPanel = false }
        case .unauthorized:
            withAnimation(.easeOut(duration: 0.2)) { showDanmuPanel = false }
            loginPrompt.show(.comment) {
                Task { _ = await viewModel.sendDanmu(text: text, colorHex: hex, type: type) }
            }
        case .failed:
            break
        }
    }

    func handleUnlockWithPoints() async {
        if await viewModel.unlockWithPoints() == .unauthorized {
            loginPrompt.show(.play) { Task { _ = await viewModel.unlockWithPoints() } }
        }
    }

    func handleWatchRewardAd() async {
        if await viewModel.requestRewardAd() == .unauthorized {
            loginPrompt.show(.play) { Task { _ = await viewModel.requestRewardAd() } }
        }
    }
}

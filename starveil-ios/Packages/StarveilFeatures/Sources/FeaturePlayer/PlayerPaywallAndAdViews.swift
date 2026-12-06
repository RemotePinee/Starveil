import AVFoundation
import CoreDesignSystem
import CoreModel
import SwiftUI

/// 三能力位付费墙浮层（对齐安卓 `TrySeeGate`：按 `canUpgrade / canRedeemPoints / canWatchAd` 动态渲染按钮）。
struct PlayerPaywallOverlay: View {
    @Environment(\.starveilTheme) private var theme
    let gate: TrySeeGate?
    let isUnlocking: Bool
    let onOpenVip: () -> Void
    let onUnlockPoints: () -> Void
    let onWatchAd: () -> Void
    let onClose: () -> Void

    var body: some View {
        VStack(spacing: 14) {
            Image(systemName: "crown.fill")
                .font(.system(size: 38))
                .foregroundStyle(theme.goldGradient)

            Text((gate?.trySeeSeconds ?? 0) > 0 ? "试看已结束" : TrySeeCopy.title)
                .font(.title3.weight(.bold))
                .foregroundStyle(theme.onImage)

            Text(TrySeeCopy.hint)
                .font(.subheadline)
                .foregroundStyle(theme.onImageSubtle)
                .multilineTextAlignment(.center)

            if isUnlocking {
                ProgressView().tint(theme.onImage)
            } else {
                actionButtons
            }

            Button("返回退出", action: onClose)
                .font(.caption.weight(.medium))
                .foregroundStyle(theme.onImageFaint)
                .padding(.top, 4)
                .buttonStyle(.plain)
        }
        .padding(DesignSpacingToken.xl)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(theme.onImageSurface.opacity(0.92).ignoresSafeArea())
    }

    private var actionButtons: some View {
        let canVip = gate?.canUpgrade ?? true
        let canPoints = (gate?.canRedeemPoints ?? false) && (gate?.pointsPrice ?? 0) > 0
        let canAd = gate?.canWatchAd ?? false

        return HStack(spacing: 12) {
            if canVip {
                StarveilCinemaCTAButton("开通会员", systemImage: "crown.fill", horizontalPadding: 28, action: onOpenVip)
            }
            if canPoints {
                Button(action: onUnlockPoints) {
                    Label("\(gate?.pointsPrice ?? 0) 积分解锁本集", systemImage: "sparkles")
                        .font(.subheadline.weight(.bold))
                        .foregroundStyle(theme.onPrimary)
                        .padding(.horizontal, 20)
                        .frame(height: 48)
                        .background(theme.brandGradient, in: Capsule())
                }
                .buttonStyle(.plain)
            }
            if canAd {
                Button(action: onWatchAd) {
                    Label("看广告解锁", systemImage: "play.tv.fill")
                        .font(.subheadline.weight(.semibold))
                        .foregroundStyle(theme.onImage)
                        .padding(.horizontal, 20)
                        .frame(height: 48)
                        .starveilGlassCapsule()
                }
                .buttonStyle(.plain)
            }
            if !canVip && !canPoints && !canAd {
                StarveilCinemaCTAButton("开通会员", systemImage: "crown.fill", horizontalPadding: 28, action: onOpenVip)
            }
        }
    }
}

/// 直投激励视频全屏播控层：播 `session.videoURL` → 每 5 秒报进度 → 倒计时归零自动核销解锁。
struct PlayerRewardAdOverlay: View {
    @Environment(\.starveilTheme) private var theme
    let session: AdRewardSession
    let onReportProgress: (Int) async -> Void
    let onComplete: () async -> Void
    let onCancel: () -> Void

    @State private var adPlayer: AVPlayer?
    @State private var elapsedSeconds = 0
    @State private var isCompleting = false

    private var remaining: Int { max(0, session.seconds - elapsedSeconds) }

    var body: some View {
        ZStack(alignment: .topTrailing) {
            theme.onImageSurface.ignoresSafeArea()
            if let adPlayer {
                PlayerVideoLayerView(player: adPlayer)
                    .ignoresSafeArea()
            } else {
                ProgressView().tint(theme.onImage)
            }

            HStack(spacing: 10) {
                Text(remaining > 0 ? "广告剩余 \(remaining)s · 完成后解锁本集" : "正在核销解锁…")
                    .font(.caption.weight(.semibold).monospacedDigit())
                    .foregroundStyle(theme.onImage)
                    .padding(.horizontal, 14)
                    .frame(height: 36)
                    .starveilGlassCapsule(clear: true)

                Button("放弃", action: onCancel)
                    .font(.caption.weight(.semibold))
                    .foregroundStyle(theme.onImageSubtle)
                    .padding(.horizontal, 12)
                    .frame(height: 36)
                    .starveilGlassCapsule(clear: true)
                    .buttonStyle(.plain)
            }
            .padding(DesignSpacingToken.lg)
        }
        .onAppear { startAdPlayback() }
        .onDisappear { adPlayer?.pause() }
        .task(id: session.token) { await runCountdownLoop() }
    }

    private func startAdPlayback() {
        guard let url = URL(string: session.videoURL) else { return }
        let player = AVPlayer(url: url)
        adPlayer = player
        player.play()
    }

    private func runCountdownLoop() async {
        let required = max(1, session.seconds)
        while !Task.isCancelled && elapsedSeconds < required {
            try? await Task.sleep(for: .seconds(1))
            guard !Task.isCancelled else { return }
            elapsedSeconds += 1
            if elapsedSeconds % 5 == 0 || elapsedSeconds >= required {
                await onReportProgress(elapsedSeconds)
            }
        }
        guard !Task.isCancelled, !isCompleting else { return }
        isCompleting = true
        await onComplete()
    }
}

/// 横屏播放器右侧液态玻璃选集/切源抽屉。
struct PlayerEpisodeDrawer: View {
    @Environment(\.starveilTheme) private var theme
    let target: PlaybackTarget
    let onSelect: (Int, Int) -> Void
    let onClose: () -> Void

    @State private var browsingSourceIndex: Int
    @State private var edgeInsets = StarveilOrientationController.shared.landscapeEdgeInsets()

    init(target: PlaybackTarget, onSelect: @escaping (Int, Int) -> Void, onClose: @escaping () -> Void) {
        self.target = target
        self.onSelect = onSelect
        self.onClose = onClose
        _browsingSourceIndex = State(initialValue: target.sourceIndex)
    }

    var body: some View {
        ZStack(alignment: .trailing) {
            Color.clear
                .contentShape(Rectangle())
                .ignoresSafeArea()
                .onTapGesture(perform: onClose)

            VStack(alignment: .leading, spacing: 14) {
                HStack {
                    Text("选集与线路")
                        .font(.headline.weight(.bold))
                        .foregroundStyle(theme.onImage)
                    Spacer()
                    StarveilGlassCircleButton(systemName: "xmark", size: 32, action: onClose)
                }

                if target.allSources.count > 1 {
                    sourceTabs
                }
                episodeGrid
            }
            .padding(DesignSpacingToken.lg)
            .frame(width: 300)
            .frame(maxHeight: .infinity, alignment: .top)
            .starveilSmokedLiquidGlassRect(cornerRadius: 24)
            .shadow(color: theme.posterShadow, radius: 22, y: 8)
            .padding(.top, edgeInsets.top)
            .padding(.bottom, edgeInsets.bottom)
            .padding(.trailing, edgeInsets.trailing)
        }
        .ignoresSafeArea(edges: .horizontal)
        .onAppear { edgeInsets = StarveilOrientationController.shared.landscapeEdgeInsets() }
        #if os(iOS)
        .onReceive(NotificationCenter.default.publisher(for: UIDevice.orientationDidChangeNotification)) { _ in
            edgeInsets = StarveilOrientationController.shared.landscapeEdgeInsets()
        }
        #endif
    }

    private var sourceTabs: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 8) {
                ForEach(Array(target.allSources.enumerated()), id: \.offset) { idx, source in
                    let active = idx == browsingSourceIndex
                    Button(source.label) { browsingSourceIndex = idx }
                        .font(.caption.weight(active ? .bold : .medium))
                        .foregroundStyle(active ? theme.onPrimary : theme.onImageSubtle)
                        .padding(.horizontal, 12)
                        .padding(.vertical, 6)
                        .background {
                            if active {
                                Capsule().fill(theme.brandGradient)
                            } else {
                                Color.clear.starveilGlassCapsule()
                            }
                        }
                        .buttonStyle(.plain)
                }
            }
        }
    }

    private var episodeGrid: some View {
        let episodes = target.allSources.indices.contains(browsingSourceIndex)
            ? target.allSources[browsingSourceIndex].episodes
            : []
        let cols = [GridItem(.adaptive(minimum: 72), spacing: 8)]
        return ScrollView(showsIndicators: false) {
            LazyVGrid(columns: cols, spacing: 8) {
                ForEach(Array(episodes.enumerated()), id: \.element.id) { idx, episode in
                    let isPlayingThis = browsingSourceIndex == target.sourceIndex && idx == target.episodeIndex
                    Button {
                        onClose()
                        onSelect(browsingSourceIndex, idx)
                    } label: {
                        Text(episode.name)
                            .font(.caption.weight(isPlayingThis ? .bold : .medium))
                            .foregroundStyle(isPlayingThis ? theme.ctaForeground : theme.onImage)
                            .lineLimit(1)
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 10)
                            .padding(.horizontal, 6)
                            .background {
                                if isPlayingThis {
                                    RoundedRectangle(cornerRadius: 10, style: .continuous)
                                        .fill(theme.ctaBackground)
                                } else {
                                    RoundedRectangle(cornerRadius: 10, style: .continuous)
                                        .fill(theme.onImage.opacity(0.14))
                                        .overlay(
                                            RoundedRectangle(cornerRadius: 10, style: .continuous)
                                                .strokeBorder(theme.glassBorder, lineWidth: 0.5)
                                        )
                                }
                            }
                    }
                    .buttonStyle(.plain)
                }
            }
        }
    }
}

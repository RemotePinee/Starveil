import CoreDesignSystem
import SwiftUI

/// JellyGo `JellyGoPlayerView` 1:1 液态玻璃控制层：44pt 顶栏 + 64/92/64 居中球形玻璃键 + 44pt 胶囊进度条（拖动 8→14pt）。
struct PlayerChromeOverlay: View {
    @Environment(\.starveilTheme) private var theme
    @ObservedObject var viewModel: PlayerViewModel
    let title: String
    let subtitle: String
    let isVisible: Bool
    let onBack: () -> Void
    let onOpenDanmuComposer: () -> Void

    @State private var isScrubbing = false
    @State private var scrubSeconds: Double = 0

    var body: some View {
        if isVisible {
            VStack(spacing: 0) {
                topBar
                Spacer()
                centerControls
                Spacer()
                bottomCluster
            }
            .padding(.horizontal, 20)
            .padding(.vertical, 16)
            .background(
                LinearGradient(
                    colors: [
                        theme.onImageSurface.opacity(0.62),
                        Color.clear,
                        Color.clear,
                        theme.onImageSurface.opacity(0.72)
                    ],
                    startPoint: .top,
                    endPoint: .bottom
                )
                .ignoresSafeArea()
                .allowsHitTesting(false)
            )
            .transition(.opacity)
        }
    }

    private var topBar: some View {
        HStack(spacing: 13) {
            Button(action: onBack) {
                Image(systemName: "xmark")
                    .font(.system(size: 18, weight: .semibold))
                    .foregroundStyle(theme.onImage)
                    .frame(width: 44, height: 44)
                    .contentShape(Circle())
                    .starveilGlassCircle(clear: true)
            }
            .buttonStyle(.plain)

            VStack(alignment: .leading, spacing: 1) {
                Text(title)
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(theme.onImage)
                    .lineLimit(1)
                if !subtitle.isEmpty {
                    Text(subtitle)
                        .font(.caption2)
                        .foregroundStyle(theme.onImageSubtle)
                        .lineLimit(1)
                }
            }
            .padding(.horizontal, 16)
            .frame(minHeight: 44)
            .starveilGlassCapsule(clear: true)

            Spacer()

            AirPlayRoutePicker(tintColor: theme.onImage)
                .frame(width: 22, height: 22)
                .frame(width: 44, height: 44)
                .starveilGlassCircle(clear: true)
        }
    }

    private var centerControls: some View {
        HStack(spacing: 52) {
            Button { viewModel.seekBy(deltaSeconds: -10) } label: {
                Image(systemName: "gobackward.10")
                    .font(.system(size: 29, weight: .medium))
                    .foregroundStyle(theme.onImage)
                    .frame(width: 64, height: 64)
                    .contentShape(Circle())
                    .starveilGlassCircle(clear: true)
            }
            .buttonStyle(.plain)

            Button { viewModel.togglePlayPause() } label: {
                Image(systemName: viewModel.isPlaying ? "pause.fill" : "play.fill")
                    .font(.system(size: 46, weight: .semibold))
                    .foregroundStyle(theme.onImage)
                    .offset(x: viewModel.isPlaying ? 0 : 3)
                    .frame(width: 92, height: 92)
                    .contentShape(Circle())
                    .starveilGlassCircle(clear: true)
            }
            .buttonStyle(.plain)

            Button { viewModel.seekBy(deltaSeconds: 10) } label: {
                Image(systemName: "goforward.10")
                    .font(.system(size: 29, weight: .medium))
                    .foregroundStyle(theme.onImage)
                    .frame(width: 64, height: 64)
                    .contentShape(Circle())
                    .starveilGlassCircle(clear: true)
            }
            .buttonStyle(.plain)
        }
    }

    private var bottomCluster: some View {
        VStack(alignment: .trailing, spacing: 10) {
            actionPillsRow
            PlayerScrubberCapsule(
                currentSeconds: viewModel.currentSeconds,
                durationSeconds: viewModel.durationSeconds,
                isScrubbing: $isScrubbing,
                scrubSeconds: $scrubSeconds,
                onSeek: { viewModel.seek(to: $0) }
            )
        }
    }

    private var actionPillsRow: some View {
        HStack(spacing: 10) {
            Spacer()
            Button {
                viewModel.danmuEnabled.toggle()
            } label: {
                Label(
                    viewModel.danmuEnabled ? "弹幕开" : "弹幕关",
                    systemImage: viewModel.danmuEnabled ? "captions.bubble.fill" : "captions.bubble"
                )
                .font(.caption.weight(.semibold))
                .foregroundStyle(viewModel.danmuEnabled ? theme.onImage : theme.onImageFaint)
                .padding(.horizontal, 12)
                .frame(height: 36)
                .starveilGlassCapsule(clear: true)
            }
            .buttonStyle(.plain)

            Button(action: onOpenDanmuComposer) {
                Label("发弹幕", systemImage: "plus.bubble")
                    .font(.caption.weight(.semibold))
                    .foregroundStyle(theme.onImage)
                    .padding(.horizontal, 12)
                    .frame(height: 36)
                    .starveilGlassCapsule(clear: true)
            }
            .buttonStyle(.plain)

            Button {
                viewModel.cycleSpeed()
            } label: {
                Text(String(format: "%.2g×", viewModel.playbackSpeed))
                    .font(.caption.weight(.bold).monospacedDigit())
                    .foregroundStyle(theme.onImage)
                    .padding(.horizontal, 14)
                    .frame(height: 36)
                    .starveilGlassCapsule(clear: true)
            }
            .buttonStyle(.plain)
        }
    }
}

private struct PlayerScrubberCapsule: View {
    @Environment(\.starveilTheme) private var theme
    let currentSeconds: Double
    let durationSeconds: Double
    @Binding var isScrubbing: Bool
    @Binding var scrubSeconds: Double
    let onSeek: (Double) -> Void

    var body: some View {
        let total = max(1.0, durationSeconds)
        let activeTime = isScrubbing ? scrubSeconds : currentSeconds
        let ratio = max(0.0, min(1.0, activeTime / total))
        let remaining = max(0.0, total - activeTime)

        HStack(spacing: 12) {
            Text(formatTime(activeTime))
                .font(.caption.monospacedDigit().weight(.medium))
                .foregroundStyle(theme.onImage)
                .frame(minWidth: 44, alignment: .leading)

            GeometryReader { proxy in
                let width = max(1, proxy.size.width)
                let barHeight: CGFloat = isScrubbing ? 14 : 8
                ZStack(alignment: .leading) {
                    Capsule()
                        .fill(theme.onImage.opacity(0.24))
                        .frame(height: barHeight)
                    Capsule()
                        .fill(theme.onImage)
                        .frame(width: width * ratio, height: barHeight)
                }
                .animation(.spring(response: 0.22, dampingFraction: 0.78), value: isScrubbing)
                .frame(maxHeight: .infinity)
                .contentShape(Rectangle())
                .gesture(
                    DragGesture(minimumDistance: 0)
                        .onChanged { value in
                            if !isScrubbing { isScrubbing = true }
                            let pct = max(0, min(1, value.location.x / width))
                            scrubSeconds = Double(pct) * total
                        }
                        .onEnded { value in
                            let pct = max(0, min(1, value.location.x / width))
                            onSeek(Double(pct) * total)
                            isScrubbing = false
                        }
                )
            }
            .frame(height: 36)

            Text("-\(formatTime(remaining))")
                .font(.caption.monospacedDigit().weight(.medium))
                .foregroundStyle(theme.onImageSubtle)
                .frame(minWidth: 48, alignment: .trailing)
        }
        .padding(.horizontal, 16)
        .frame(height: 44)
        .starveilGlassCapsule(clear: true)
    }

    private func formatTime(_ seconds: Double) -> String {
        let total = max(0, Int(seconds))
        let hours = total / 3600
        let mins = (total % 3600) / 60
        let secs = total % 60
        if hours > 0 {
            return String(format: "%d:%02d:%02d", hours, mins, secs)
        }
        return String(format: "%02d:%02d", mins, secs)
    }
}

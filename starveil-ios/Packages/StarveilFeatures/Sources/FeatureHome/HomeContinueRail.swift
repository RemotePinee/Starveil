import CoreDesignSystem
import CoreModel
import SwiftUI

/// JellyGo `BackdropCardView` 1:1 复刻：280×157.5 宽图 + 底部 44pt `VariableBlurView` 渐进模糊条（播放标 + 32×4 微进度条 + 时长）。
struct HomeContinueRail: View {
    @Environment(\.starveilTheme) private var theme
    let items: [ContinueWatchingItem]
    let onSelectVod: (Int) -> Void

    private let cardWidth: CGFloat = 280
    private let cardHeight: CGFloat = 157.5

    var body: some View {
        if !items.isEmpty {
            VStack(alignment: .leading, spacing: 12) {
                Text("继续观看")
                    .font(.title3.bold())
                    .foregroundStyle(theme.textPrimary)
                    .padding(.horizontal, 20)

                ScrollView(.horizontal, showsIndicators: false) {
                    LazyHStack(spacing: 14) {
                        ForEach(items) { item in
                            continueCard(item)
                        }
                    }
                    .starveilScrollTargetLayout()
                    .padding(.horizontal, 20)
                }
                .starveilCardScrollSnapping()
            }
        }
    }

    private func continueCard(_ item: ContinueWatchingItem) -> some View {
        let ratio = min(max(Double(item.progressSeconds) / 1800.0, 0.08), 1.0)
        return Button {
            StarveilZoomContext.announce(vodId: item.vodId, sourceId: "continue-\(item.vodId)")
            onSelectVod(item.vodId)
        } label: {
            VStack(alignment: .leading, spacing: 6) {
                ZStack(alignment: .bottom) {
                    StarveilPosterImage(urlString: item.coverURL, cornerRadius: 12)
                        .frame(width: cardWidth, height: cardHeight)
                        .starveilZoomSource("continue-\(item.vodId)")
                        .shadow(color: theme.posterShadow, radius: 6, y: 3)

                    playBlurStrip(ratio: ratio, progressSeconds: item.progressSeconds)
                }
                .frame(width: cardWidth, height: cardHeight)

                VStack(alignment: .leading, spacing: 2) {
                    Text(item.vodName)
                        .font(.caption.weight(.medium))
                        .foregroundStyle(theme.textPrimary)
                        .lineLimit(1)
                    Text("第\(max(1, item.episodeIndex + 1))集 · 已看 \(formatTime(item.progressSeconds))")
                        .font(.caption2)
                        .foregroundStyle(theme.textMuted)
                        .lineLimit(1)
                }
                .frame(width: cardWidth, alignment: .leading)
            }
        }
        .buttonStyle(StarveilCardPressStyle())
    }

    private func playBlurStrip(ratio: Double, progressSeconds: Int) -> some View {
        VariableBlurView(startPoint: 0, endPoint: 0.5)
            .frame(width: cardWidth, height: 44)
            .clipShape(
                UnevenRoundedRectangle(
                    topLeadingRadius: 0,
                    bottomLeadingRadius: 12,
                    bottomTrailingRadius: 12,
                    topTrailingRadius: 0,
                    style: .continuous
                )
            )
            .overlay(alignment: .bottom) {
                HStack(spacing: 6) {
                    Image(systemName: "play.fill")
                        .font(.caption)
                        .foregroundStyle(theme.onImage)

                    ZStack(alignment: .leading) {
                        Capsule().fill(theme.onImage.opacity(0.3))
                        Capsule()
                            .fill(theme.onImage)
                            .frame(width: 32 * ratio)
                    }
                    .frame(width: 32, height: 4)

                    Text(formatTime(progressSeconds))
                        .font(.caption2)
                        .foregroundStyle(theme.onImageSubtle)
                        .fixedSize()

                    Spacer()
                }
                .padding(.horizontal, 10)
                .padding(.bottom, 6)
            }
    }

    private func formatTime(_ seconds: Int) -> String {
        let mins = max(0, seconds) / 60
        let secs = max(0, seconds) % 60
        return String(format: "%02d:%02d", mins, secs)
    }
}

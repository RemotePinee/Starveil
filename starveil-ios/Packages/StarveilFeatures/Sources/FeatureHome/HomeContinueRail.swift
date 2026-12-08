import CoreDesignSystem
import CoreModel
import SwiftUI

/// 首页「继续观看」紧凑横卡：176×99（16:9）横版海报 + 贴底 3pt 进度条，片名与集数时长放在海报下方，不压画面。
struct HomeContinueRail: View {
    @Environment(\.starveilTheme) private var theme
    let items: [ContinueWatchingItem]
    let onSelectItem: (ContinueWatchingItem) -> Void

    private let cardWidth: CGFloat = 176
    private let cardHeight: CGFloat = 99

    var body: some View {
        if !items.isEmpty {
            VStack(alignment: .leading, spacing: 10) {
                Text("继续观看")
                    .font(.title3.bold())
                    .foregroundStyle(theme.textPrimary)
                    .padding(.horizontal, 20)

                ScrollView(.horizontal, showsIndicators: false) {
                    LazyHStack(alignment: .top, spacing: 12) {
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
        Button {
            StarveilZoomContext.announce(vodId: item.vodId, sourceId: "continue-\(item.vodId)")
            onSelectItem(item)
        } label: {
            VStack(alignment: .leading, spacing: 6) {
                StarveilPosterImage(urlString: item.landscapeCoverURL, cornerRadius: AppShape.md)
                    .frame(width: cardWidth, height: cardHeight)
                    .overlay(alignment: .bottom) { progressLine(item) }
                    .clipShape(RoundedRectangle(cornerRadius: AppShape.md, style: .continuous))
                    .starveilZoomSource("continue-\(item.vodId)")

                VStack(alignment: .leading, spacing: 2) {
                    Text(item.vodName)
                        .font(.footnote.weight(.semibold))
                        .foregroundStyle(theme.textPrimary)
                        .lineLimit(1)
                    Text("第\(max(1, item.episodeIndex + 1))集 · \(formatTime(item.progressSeconds))")
                        .font(.caption2)
                        .monospacedDigit()
                        .foregroundStyle(theme.textMuted)
                        .lineLimit(1)
                }
                .frame(width: cardWidth, alignment: .leading)
            }
        }
        .buttonStyle(StarveilCardPressStyle())
    }

    private func progressLine(_ item: ContinueWatchingItem) -> some View {
        let ratio = min(max(Double(item.progressSeconds) / 1500.0, 0.06), 1.0)
        return ZStack(alignment: .leading) {
            Rectangle().fill(theme.onImageSurface.opacity(0.45))
            Rectangle()
                .fill(theme.primary)
                .frame(width: cardWidth * ratio)
        }
        .frame(height: 3)
    }

    private func formatTime(_ seconds: Int) -> String {
        let mins = max(0, seconds) / 60
        let secs = max(0, seconds) % 60
        return String(format: "%02d:%02d", mins, secs)
    }
}

import CoreDesignSystem
import CoreModel
import SwiftUI

/// JellyGo `PosterCardView` 1:1 复刻：2:3 海报（圆角 10）+ 底部渐变片名压图（11pt semibold 白）+ 极简年份/状态副标题。
struct HomePosterCard: View {
    @Environment(\.starveilTheme) private var theme
    let vod: VodSummary
    var fixedWidth: CGFloat?
    let onTap: () -> Void

    var body: some View {
        Button {
            StarveilZoomContext.announce(vodId: vod.id, sourceId: "poster-\(vod.id)")
            onTap()
        } label: {
            VStack(alignment: .leading, spacing: 6) {
                ZStack(alignment: .bottomLeading) {
                    StarveilPosterImage(urlString: vod.coverURL, cornerRadius: 10)
                        .aspectRatio(2.0 / 3.0, contentMode: .fit)
                        .starveilZoomSource("poster-\(vod.id)")

                    LinearGradient(
                        colors: [theme.heroScrimStart, theme.onImageSurface.opacity(0.7)],
                        startPoint: .center,
                        endPoint: .bottom
                    )
                    .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                    .allowsHitTesting(false)

                    Text(vod.name)
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundStyle(theme.onImage)
                        .lineLimit(2)
                        .padding(.horizontal, 7)
                        .padding(.bottom, 6)
                }
                .shadow(color: theme.posterShadow, radius: 6, y: 3)

                Text(subtitleText)
                    .font(.caption2)
                    .foregroundStyle(theme.textFaint)
                    .lineLimit(1)
            }
            .frame(width: fixedWidth, alignment: .leading)
        }
        .buttonStyle(.plain)
    }

    private var subtitleText: String {
        if !vod.year.isEmpty { return vod.year }
        if !vod.remarks.isEmpty { return vod.remarks }
        return " "
    }
}

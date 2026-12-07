import CoreDesignSystem
import CoreModel
import SwiftUI

/// 极简影院风海报卡：2:3 海报（圆角 10）+ 底部渐变片名压图，底部零多余年份行。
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
            ZStack(alignment: .bottomLeading) {
                StarveilPosterImage(urlString: vod.coverURL, cornerRadius: 10)
                    .aspectRatio(2.0 / 3.0, contentMode: .fit)
                    .starveilZoomSource("poster-\(vod.id)")

                LinearGradient(
                    colors: [theme.heroScrimStart, theme.onImageSurface.opacity(0.72)],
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
                    .padding(.bottom, 7)
            }
            .shadow(color: theme.posterShadow, radius: 6, y: 3)
            .frame(width: fixedWidth, alignment: .leading)
        }
        .buttonStyle(StarveilCardPressStyle())
    }
}

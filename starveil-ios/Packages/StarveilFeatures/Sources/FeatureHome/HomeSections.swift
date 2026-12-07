import CoreDesignSystem
import CoreModel
import SwiftUI

/// JellyGo `SectionHeaderView` 1:1 复刻：20pt 左右边距 + `.title3.bold()` + 右侧轻量 `全部 ›`。
struct HomeSectionHeader: View {
    @Environment(\.starveilTheme) private var theme
    let title: String
    let subtitle: String
    let onMore: (() -> Void)?

    var body: some View {
        HStack(alignment: .firstTextBaseline) {
            Text(title)
                .font(.title3.bold())
                .foregroundStyle(theme.textPrimary)
            Spacer()
            if let onMore {
                Button(action: onMore) {
                    HStack(spacing: 3) {
                        Text("全部")
                        Image(systemName: "chevron.right")
                            .font(.caption.weight(.semibold))
                    }
                    .font(.subheadline)
                    .foregroundStyle(theme.textMuted)
                }
                .buttonStyle(.plain)
            }
        }
        .padding(.horizontal, 20)
    }
}

/// 快捷入口：极简毛玻璃胶囊条。
struct HomeLinksRow: View {
    @Environment(\.starveilTheme) private var theme
    let links: [QuickLinkItem]
    let onTap: (QuickLinkItem) -> Void

    var body: some View {
        if !links.isEmpty {
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(spacing: 10) {
                    ForEach(links) { item in
                        Button { onTap(item) } label: {
                            HStack(spacing: 8) {
                                if !item.iconURL.isEmpty {
                                    StarveilPosterImage(urlString: item.iconURL, cornerRadius: 6)
                                        .frame(width: 22, height: 22)
                                }
                                Text(item.title)
                                    .font(.caption.weight(.semibold))
                                    .foregroundStyle(theme.textPrimary)
                                    .lineLimit(1)
                            }
                            .padding(.horizontal, 14)
                            .padding(.vertical, 8)
                            .starveilGlassCapsule()
                        }
                        .buttonStyle(.plain)
                    }
                }
                .padding(.horizontal, 20)
            }
        }
    }
}

/// 值得一看：JellyGo 16:9 宽图横滑轨（280×157.5，底部柔暗渐变 + 简洁片名）。
struct HomeEditorialRow: View {
    @Environment(\.starveilTheme) private var theme
    let vods: [VodSummary]
    let onSelectVod: (Int) -> Void

    private let cardWidth: CGFloat = 280
    private let cardHeight: CGFloat = 157.5

    var body: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            LazyHStack(spacing: 14) {
                ForEach(vods) { vod in
                    editorialCard(vod)
                }
            }
            .starveilScrollTargetLayout()
            .padding(.horizontal, 20)
        }
        .starveilCardScrollSnapping()
    }

    private func editorialCard(_ vod: VodSummary) -> some View {
        Button {
            StarveilZoomContext.announce(vodId: vod.id, sourceId: "ed-\(vod.id)")
            onSelectVod(vod.id)
        } label: {
            VStack(alignment: .leading, spacing: 6) {
                ZStack(alignment: .bottomLeading) {
                    StarveilPosterImage(
                        urlString: vod.backdropURL.isEmpty ? vod.coverURL : vod.backdropURL,
                        cornerRadius: 12
                    )
                    .frame(width: cardWidth, height: cardHeight)
                    .starveilZoomSource("ed-\(vod.id)")
                    .shadow(color: theme.posterShadow, radius: 6, y: 3)

                    LinearGradient(
                        colors: [theme.heroScrimStart, theme.onImageSurface.opacity(0.65)],
                        startPoint: .center,
                        endPoint: .bottom
                    )
                    .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
                    .allowsHitTesting(false)
                }
                .frame(width: cardWidth, height: cardHeight)

                VStack(alignment: .leading, spacing: 2) {
                    Text(vod.name)
                        .font(.caption.weight(.medium))
                        .foregroundStyle(theme.textPrimary)
                        .lineLimit(1)
                    let desc = vod.blurb.isEmpty ? vod.remarks : vod.blurb
                    if !desc.isEmpty {
                        Text(desc)
                            .font(.caption2)
                            .foregroundStyle(theme.textMuted)
                            .lineLimit(1)
                    }
                }
                .frame(width: cardWidth, alignment: .leading)
            }
        }
        .buttonStyle(StarveilCardPressStyle())
    }
}

/// 首页专题横滑轨：受 `home_modules` 的 `topic` 控制，无独立专题列表页，点击直达专题详情。
struct HomeTopicRow: View {
    @Environment(\.starveilTheme) private var theme
    let topics: [TopicItem]
    let onSelectTopic: (String) -> Void

    private let cardWidth: CGFloat = 220
    private let cardHeight: CGFloat = 124

    var body: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            LazyHStack(spacing: 12) {
                ForEach(topics) { topic in
                    Button { onSelectTopic(topic.id) } label: {
                        topicCard(topic)
                    }
                    .buttonStyle(StarveilCardPressStyle())
                }
            }
            .starveilScrollTargetLayout()
            .padding(.horizontal, 20)
        }
        .starveilCardScrollSnapping()
    }

    private func topicCard(_ topic: TopicItem) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            ZStack(alignment: .bottomLeading) {
                StarveilPosterImage(urlString: topic.coverURL, cornerRadius: 12)
                    .frame(width: cardWidth, height: cardHeight)
                    .shadow(color: theme.posterShadow, radius: 6, y: 3)

                LinearGradient(
                    colors: [theme.heroScrimStart, theme.onImageSurface.opacity(0.65)],
                    startPoint: .center,
                    endPoint: .bottom
                )
                .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
                .allowsHitTesting(false)
            }
            .frame(width: cardWidth, height: cardHeight)

            Text(topic.name)
                .font(.caption.weight(.semibold))
                .foregroundStyle(theme.textPrimary)
                .lineLimit(1)
                .frame(width: cardWidth, alignment: .leading)
        }
    }
}

/// 热门榜单横轨：JellyGo `PosterCardView`（120×180）+ 克制左上角序号。
struct HomeRankRow: View {
    @Environment(\.starveilTheme) private var theme
    let vods: [VodSummary]
    let onSelectVod: (Int) -> Void

    var body: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            LazyHStack(alignment: .top, spacing: 12) {
                ForEach(Array(vods.enumerated()), id: \.element.id) { index, vod in
                    ZStack(alignment: .topLeading) {
                        HomePosterCard(vod: vod, fixedWidth: 120) { onSelectVod(vod.id) }
                        Text("\(index + 1)")
                            .font(.caption2.weight(.heavy))
                            .foregroundStyle(index < 3 ? theme.ctaForeground : theme.onImage)
                            .frame(width: 22, height: 22)
                            .background(
                                index < 3 ? theme.brandGold : theme.onImageSurface.opacity(0.65),
                                in: Circle()
                            )
                            .padding(DesignSpacingToken.xs)
                            .allowsHitTesting(false)
                    }
                }
            }
            .padding(.horizontal, 20)
        }
    }
}

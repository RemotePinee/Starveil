import CoreDesignSystem
import CoreModel
import SwiftUI

/// iOS 26 影院质感 AI 推荐片卡轨（2:3 竖版海报 + 液态玻璃播放圆钮 + 液态玻璃求片卡）。
struct AssistantCardsRail: View {
    @Environment(\.starveilTheme) private var theme
    let cards: [AssistantCard]
    let wishlistHits: [String: Int]
    let onSelectVod: (Int, Int) -> Void
    let onRequestWishlist: (AssistantCard) -> Void

    var body: some View {
        let playable = cards.filter { $0.availability != .unlisted }
        let unlisted = cards.filter { $0.availability == .unlisted }
        VStack(alignment: .leading, spacing: DesignSpacingToken.md) {
            if !playable.isEmpty {
                VStack(alignment: .leading, spacing: DesignSpacingToken.xs) {
                    groupHeader(
                        icon: "checkmark.circle.fill",
                        title: "站内已收录 · \(playable.count) 部可播",
                        tint: theme.primary
                    )
                    ScrollView(.horizontal, showsIndicators: false) {
                        HStack(alignment: .top, spacing: 12) {
                            ForEach(Array(playable.enumerated()), id: \.element.id) { index, card in
                                playableCard(card, position: index + 1)
                            }
                        }
                    }
                }
            }
            if !unlisted.isEmpty {
                VStack(alignment: .leading, spacing: DesignSpacingToken.xs) {
                    groupHeader(
                        icon: "bookmark.circle.fill",
                        title: "暂未收录 · \(unlisted.count) 部可求片",
                        tint: theme.brandGold
                    )
                    ForEach(unlisted) { card in
                        unlistedCard(card)
                    }
                }
            }
        }
    }

    private func groupHeader(icon: String, title: String, tint: Color) -> some View {
        HStack(spacing: DesignSpacingToken.xxs) {
            Image(systemName: icon)
                .font(.caption2.weight(.semibold))
                .foregroundStyle(tint)
            Text(title)
                .font(.caption.weight(.semibold))
                .foregroundStyle(theme.onImageSubtle)
        }
    }

    private func playableCard(_ card: AssistantCard, position: Int) -> some View {
        Button { onSelectVod(card.vodId, position) } label: {
            VStack(alignment: .leading, spacing: 6) {
                ZStack(alignment: .bottomTrailing) {
                    StarveilPosterImage(urlString: card.poster, cornerRadius: AppShape.md)
                        .frame(width: 112, height: 162)
                        .overlay {
                            RoundedRectangle(cornerRadius: AppShape.md, style: .continuous)
                                .strokeBorder(theme.divider, lineWidth: 0.5)
                        }
                        .shadow(color: theme.posterShadow, radius: 6, y: 3)

                    Image(systemName: "play.fill")
                        .font(.system(size: 10, weight: .bold))
                        .foregroundStyle(theme.onImage)
                        .frame(width: 28, height: 28)
                        .starveilGlassCircle()
                        .padding(DesignSpacingToken.xs)
                }

                Text(card.name)
                    .font(.caption.weight(.semibold))
                    .foregroundStyle(theme.onImage)
                    .lineLimit(1)
                if !card.reason.isEmpty {
                    Text(card.reason)
                        .font(.caption2)
                        .foregroundStyle(theme.onImageFaint)
                        .lineLimit(2)
                }
            }
            .frame(width: 112, alignment: .leading)
        }
        .buttonStyle(StarveilCardPressStyle())
    }

    private func unlistedCard(_ card: AssistantCard) -> some View {
        let hits = wishlistHits[card.name.trimmingCharacters(in: .whitespacesAndNewlines)]
        return VStack(alignment: .leading, spacing: DesignSpacingToken.xs) {
            HStack(spacing: 6) {
                Image(systemName: "film.stack")
                    .font(.caption2.weight(.semibold))
                    .foregroundStyle(theme.brandGold)
                Text("片库暂未收录")
                    .font(.caption2.weight(.semibold))
                    .foregroundStyle(theme.onImageFaint)
            }
            Text(card.name)
                .font(.subheadline.weight(.semibold))
                .foregroundStyle(theme.onImage)
            if !card.reason.isEmpty {
                Text(card.reason)
                    .font(.caption)
                    .foregroundStyle(theme.onImageFaint)
                    .lineLimit(3)
            }
            wishlistButton(card: card, hits: hits)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(DesignSpacingToken.md)
        .starveilLiquidGlassSurface(cornerRadius: AppShape.xl, interactive: false)
    }

    private func wishlistButton(card: AssistantCard, hits: Int?) -> some View {
        Button {
            onRequestWishlist(card)
        } label: {
            Label(
                hits == nil ? "求片收录" : "已登记 · \(hits ?? 1) 人求片",
                systemImage: hits == nil ? "bookmark" : "checkmark"
            )
            .font(.caption.weight(.semibold))
            .foregroundStyle(hits == nil ? theme.ctaForeground : theme.brandGold)
            .padding(.horizontal, DesignSpacingToken.md)
            .padding(.vertical, 7)
            .background(
                hits == nil ? theme.ctaBackground : theme.brandGold.opacity(0.16),
                in: Capsule()
            )
        }
        .buttonStyle(StarveilButtonPressStyle())
        .disabled(hits != nil)
        .padding(.top, 2)
    }
}

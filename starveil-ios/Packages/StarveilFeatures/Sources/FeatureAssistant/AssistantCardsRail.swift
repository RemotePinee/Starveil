import CoreDesignSystem
import CoreModel
import SwiftUI

/// AI 助手推荐片卡轨（可播横滑海报卡 + 未收录求片卡片）。
struct AssistantCardsRail: View {
    @Environment(\.starveilTheme) private var theme
    let cards: [AssistantCard]
    let wishlistHits: [String: Int]
    let onSelectVod: (Int) -> Void
    let onRequestWishlist: (AssistantCard) -> Void

    var body: some View {
        let playable = cards.filter { $0.availability == .playable }
        let unlisted = cards.filter { $0.availability == .unlisted }
        VStack(alignment: .leading, spacing: DesignSpacingToken.sm) {
            if !playable.isEmpty {
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: DesignSpacingToken.sm) {
                        ForEach(playable) { card in
                            playableCard(card)
                        }
                    }
                }
            }
            ForEach(unlisted) { card in
                unlistedCard(card)
            }
        }
    }

    private func playableCard(_ card: AssistantCard) -> some View {
        Button { onSelectVod(card.vodId) } label: {
            VStack(alignment: .leading, spacing: DesignSpacingToken.xs) {
                ZStack(alignment: .bottomTrailing) {
                    StarveilPosterImage(urlString: card.poster, cornerRadius: AppShape.sm)
                        .frame(width: IconSize.xxl * 2.5, height: IconSize.xxl * 3.75)
                    Label("播放", systemImage: "play.fill")
                        .font(.caption2.bold())
                        .foregroundStyle(theme.onPrimary)
                        .padding(.horizontal, DesignSpacingToken.xs)
                        .padding(.vertical, DesignSpacingToken.xxs)
                        .background(theme.primary, in: Capsule())
                        .padding(DesignSpacingToken.xs)
                }
                Text(card.name)
                    .font(.caption.bold())
                    .foregroundStyle(theme.textPrimary)
                    .lineLimit(1)
                if !card.reason.isEmpty {
                    Text(card.reason)
                        .font(.caption2)
                        .foregroundStyle(theme.textMuted)
                        .lineLimit(2)
                }
            }
            .frame(width: IconSize.xxl * 2.5, alignment: .leading)
        }
        .buttonStyle(.plain)
    }

    private func unlistedCard(_ card: AssistantCard) -> some View {
        let hits = wishlistHits[card.name.trimmingCharacters(in: .whitespacesAndNewlines)]
        return VStack(alignment: .leading, spacing: DesignSpacingToken.xs) {
            HStack(spacing: DesignSpacingToken.xs) {
                Image(systemName: "film")
                    .foregroundStyle(theme.textMuted)
                Text("片库暂未收录")
                    .font(.caption)
                    .foregroundStyle(theme.textMuted)
            }
            Text(card.name)
                .font(.subheadline.bold())
                .foregroundStyle(theme.textPrimary)
            if !card.reason.isEmpty {
                Text(card.reason)
                    .font(.caption)
                    .foregroundStyle(theme.textMuted)
                    .lineLimit(3)
            }
            Button {
                onRequestWishlist(card)
            } label: {
                Label(
                    hits == nil ? "求片收录" : "已登记 · \(hits ?? 1) 人求片",
                    systemImage: hits == nil ? "bookmark" : "checkmark"
                )
                .font(.caption.bold())
                .foregroundStyle(hits == nil ? theme.onPrimary : theme.primary)
                .padding(.horizontal, DesignSpacingToken.md)
                .padding(.vertical, DesignSpacingToken.xs)
                .background(hits == nil ? theme.primary : theme.chipBackground, in: Capsule())
            }
            .buttonStyle(.plain)
            .disabled(hits != nil)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(DesignSpacingToken.md)
        .background(theme.surfaceCard, in: RoundedRectangle(cornerRadius: AppShape.md))
    }
}

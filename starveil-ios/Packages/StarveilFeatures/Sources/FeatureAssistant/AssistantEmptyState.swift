import CoreDesignSystem
import SwiftUI

/// iOS 26 原生液态玻璃 AI 选片空态引导：微光 AI 徽章 + 编辑级排版 + 2×2 液态玻璃灵感磁贴 + 轻胶囊快捷提问。
struct AssistantEmptyState: View {
    @Environment(\.starveilTheme) private var theme
    let onAsk: (String) -> Void

    private struct PromptPreset: Identifiable {
        var id: String { title }
        let icon: String
        let title: String
        let prompt: String
        let hint: String
        let accentGold: Bool
    }

    private let prompts: [PromptPreset] = [
        PromptPreset(
            icon: "sparkles", title: "高分悬疑",
            prompt: "推荐几部反转不断的高分悬疑片", hint: "推理反转 · 口碑佳作", accentGold: true
        ),
        PromptPreset(
            icon: "flame.fill", title: "热播国漫",
            prompt: "推荐最近热门的高燃修仙国漫", hint: "高燃奇幻 · 热门连载", accentGold: false
        ),
        PromptPreset(
            icon: "face.smiling.inverse", title: "下饭喜剧",
            prompt: "推荐轻松解压的下饭喜剧电影", hint: "轻松解压 · 周末必看", accentGold: false
        ),
        PromptPreset(
            icon: "moon.stars.fill", title: "深夜惊悚",
            prompt: "推荐节奏紧凑的高能惊悚片", hint: "高能刺激 · 深夜片单", accentGold: true
        )
    ]

    private let quickChips = [
        "类似《庆余年》的古装权谋",
        "豆瓣 8.5 以上治愈电影",
        "适合周末刷完的短剧"
    ]

    var body: some View {
        VStack(spacing: DesignSpacingToken.lg) {
            heroEmblem
            promptGrid
            quickChipStack
        }
        .padding(.horizontal, DesignSpacingToken.lg)
        .padding(.vertical, DesignSpacingToken.md)
    }

    private var heroEmblem: some View {
        VStack(spacing: DesignSpacingToken.sm) {
            ZStack {
                Circle()
                    .fill(theme.primary.opacity(0.18))
                    .frame(width: 96, height: 96)
                    .blur(radius: 26)
                StarveilLottieView(assetName: "home_logo_ai", loop: true, speed: 0.9)
                    .frame(width: 52, height: 52)
                    .frame(width: 72, height: 72)
                    .starveilGlassCircle()
            }

            VStack(spacing: DesignSpacingToken.xxs) {
                Text("今天想看点什么")
                    .font(.title2.weight(.bold))
                    .foregroundStyle(theme.onImage)
                Text("说一段模糊剧情、演员导演或此刻心情，星幕 AI 帮你精准挑片")
                    .font(.footnote)
                    .foregroundStyle(theme.onImageFaint)
                    .multilineTextAlignment(.center)
                    .frame(maxWidth: 280)
            }
        }
    }

    private var promptGrid: some View {
        LazyVGrid(
            columns: [
                GridItem(.flexible(), spacing: 12),
                GridItem(.flexible(), spacing: 12)
            ],
            spacing: 12
        ) {
            ForEach(prompts) { item in
                Button { onAsk(item.prompt) } label: {
                    promptTile(
                        icon: item.icon,
                        title: item.title,
                        hint: item.hint,
                        tint: item.accentGold ? theme.brandGold : theme.primary
                    )
                }
                .buttonStyle(StarveilCardPressStyle())
            }
        }
    }

    private func promptTile(icon: String, title: String, hint: String, tint: Color) -> some View {
        VStack(alignment: .leading, spacing: 14) {
            HStack {
                Image(systemName: icon)
                    .font(.system(size: 15, weight: .semibold))
                    .foregroundStyle(tint)
                    .frame(width: 34, height: 34)
                    .background(tint.opacity(0.15), in: Circle())
                Spacer()
                Image(systemName: "arrow.up.right")
                    .font(.caption2.weight(.semibold))
                    .foregroundStyle(theme.onImageFaint.opacity(0.55))
            }
            VStack(alignment: .leading, spacing: 3) {
                Text(title)
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(theme.onImage)
                Text(hint)
                    .font(.caption)
                    .foregroundStyle(theme.onImageFaint)
                    .lineLimit(1)
            }
        }
        .padding(DesignSpacingToken.md)
        .frame(maxWidth: .infinity, minHeight: 102, alignment: .leading)
        .contentShape(RoundedRectangle(cornerRadius: AppShape.xl, style: .continuous))
        .starveilLiquidGlassSurface(cornerRadius: AppShape.xl, interactive: true)
    }

    private var quickChipStack: some View {
        VStack(spacing: DesignSpacingToken.xs) {
            ForEach(quickChips, id: \.self) { query in
                Button { onAsk(query) } label: {
                    HStack(spacing: DesignSpacingToken.xs) {
                        Image(systemName: "sparkle")
                            .font(.caption2.weight(.semibold))
                            .foregroundStyle(theme.brandGold)
                        Text(query)
                            .font(.caption.weight(.medium))
                            .foregroundStyle(theme.onImageSubtle)
                            .lineLimit(1)
                        Spacer()
                        Image(systemName: "chevron.right")
                            .font(.caption2.weight(.semibold))
                            .foregroundStyle(theme.onImageFaint.opacity(0.5))
                    }
                    .padding(.horizontal, DesignSpacingToken.md)
                    .padding(.vertical, 11)
                    .contentShape(Capsule())
                    .starveilLiquidGlassCapsule(interactive: true)
                }
                .buttonStyle(.plain)
            }
        }
    }
}

import CoreDesignSystem
import SwiftUI

/// AI 助手空态引导视图：垂直居中，无旧版 Logo。
struct AssistantEmptyState: View {
    @Environment(\.starveilTheme) private var theme
    let onAsk: (String) -> Void

    private let examples = [
        ("高分悬疑", "悬疑", "推理反转 · 口碑佳作"),
        ("热播国漫", "修仙", "高燃奇幻 · 热门连载"),
        ("下饭喜剧", "喜剧", "轻松解压 · 适合周末"),
        ("惊悚精选", "恐怖", "高能刺激 · 深夜片单")
    ]

    var body: some View {
        VStack(spacing: DesignSpacingToken.lg) {
            VStack(spacing: DesignSpacingToken.xs) {
                Text("告诉我你想看什么")
                    .font(.title3.bold())
                    .foregroundStyle(theme.textPrimary)
                Text("记住一段模糊剧情、某个导演演员，或当下心情，AI 帮你从片库精准挑片")
                    .font(.caption)
                    .foregroundStyle(theme.textMuted)
                    .multilineTextAlignment(.center)
            }
            HStack(spacing: DesignSpacingToken.xs) {
                ForEach(["剧情线索", "演员导演", "情绪片单", "相似推荐"], id: \.self) { cap in
                    Text(cap)
                        .font(.caption2)
                        .foregroundStyle(theme.textPrimary)
                        .padding(.horizontal, DesignSpacingToken.sm)
                        .padding(.vertical, DesignSpacingToken.xs)
                        .background(theme.chipBackground, in: Capsule())
                }
            }
            LazyVGrid(
                columns: [
                    GridItem(.flexible(), spacing: DesignSpacingToken.sm),
                    GridItem(.flexible(), spacing: DesignSpacingToken.sm)
                ],
                spacing: DesignSpacingToken.sm
            ) {
                ForEach(examples, id: \.0) { tag, prompt, hint in
                    Button { onAsk(prompt) } label: {
                        VStack(alignment: .leading, spacing: DesignSpacingToken.xs) {
                            Text(tag)
                                .font(.subheadline.bold())
                                .foregroundStyle(theme.textPrimary)
                            Text(hint)
                                .font(.caption)
                                .foregroundStyle(theme.textMuted)
                                .lineLimit(1)
                        }
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .padding(DesignSpacingToken.md)
                        .background(theme.surfaceCard, in: RoundedRectangle(cornerRadius: AppShape.md))
                    }
                    .buttonStyle(.plain)
                }
            }
        }
        .padding(DesignSpacingToken.md)
    }
}
